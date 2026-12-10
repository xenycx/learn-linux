// Package lab talks to the lab helper, lab/server.mjs: a small Node server
// that runs lab VMs (unkernel is a Node package) and the exercise verifier.
// The helper starts on first use as a child process, listens on 127.0.0.1
// only, and is started again if it dies.
package lab

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/xenycx/learn-linux/internal/config"
	"github.com/xenycx/learn-linux/internal/oracle"
	"github.com/xenycx/learn-linux/internal/workbook"
)

type kindKey struct{}

// WithOracle marks a check as one for the Oracle subject: its VMs get sqlplus,
// the network to the database, and fresh database accounts.
func WithOracle(ctx context.Context) context.Context { return context.WithValue(ctx, kindKey{}, "oracle") }

// IsOracle says whether ctx carries WithOracle.
func IsOracle(ctx context.Context) bool { v, _ := ctx.Value(kindKey{}).(string); return v == "oracle" }

// ErrNoOracle: an Oracle check with no database configured.
var ErrNoOracle = errors.New("the Oracle database is not set up (ORACLE_URL)")

// VerifyVersion is the version of the verifier rules. Bump it (here and in
// lab/server.mjs) when the checks get stricter: the autopilot then re-checks
// every published day and sends the ones that fail to the AI for a rewrite.
// 1: task paths must exist; all setups run together in page order.
const VerifyVersion = 1

// Failure is one exercise or example that did not pass.
type Failure struct {
	ID       string `json:"id"`
	Phase    string `json:"phase"`
	Problem  string `json:"problem"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
	ExitCode *int   `json:"exitCode,omitempty"`
}

// Result is what a verify run found. It is stored as the day's verification.
type Result struct {
	OK       bool      `json:"ok"`
	Failures []Failure `json:"failures"`
}

// Res is the result of one script.
type Res struct {
	ExitCode *int   `json:"exitCode"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
}

// Events get the helper's log lines and progress while a verify runs. Both may be nil.
type Events struct {
	Log      func(line string)
	Progress func(step string, current, total int, label string)
}

// Client starts and talks to the helper.
type Client struct {
	node, script string
	port         int
	env          []string
	http         *http.Client

	start sync.Mutex // one Start at a time

	state   sync.Mutex // guards the fields below
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	running bool
	exited  chan struct{}

	// Oracle checks: the accounts, and the lab network (the app's /lab/net).
	Oracle *oracle.Manager
	NetURL string
}

// New makes a client. Nothing starts until the first call.
// LAB_PORT (default 3199) and LAB_SCRIPT (default lab/server.mjs) can be set.
func New(cfg config.Config) *Client {
	port, err := strconv.Atoi(os.Getenv("LAB_PORT"))
	if err != nil || port <= 0 {
		port = 3199
	}
	script := os.Getenv("LAB_SCRIPT")
	if script == "" {
		script = "lab/server.mjs"
	}
	node := cfg.LabNode
	if node == "" {
		node = "node"
	}
	env := append(os.Environ(),
		"LAB_PORT="+strconv.Itoa(port),
		"LAB_STDIN_WATCH=1",
		"VM_DIR="+cfg.VMDir,
		"VM_MEMORY_MIB="+strconv.Itoa(cfg.VMMemoryMiB),
	)
	if cfg.VMImagePath != "" {
		env = append(env, "VM_IMAGE_PATH="+cfg.VMImagePath)
	}
	return &Client{node: node, script: script, port: port, env: env, http: &http.Client{}}
}

func (c *Client) url(path string) string {
	return "http://127.0.0.1:" + strconv.Itoa(c.port) + path
}

func (c *Client) healthy(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.url("/healthz"), nil)
	res, err := c.http.Do(req)
	if err != nil {
		return false
	}
	var h struct {
		OK            bool `json:"ok"`
		VerifyVersion int  `json:"verifyVersion"`
	}
	_ = json.NewDecoder(res.Body).Decode(&h)
	res.Body.Close()
	if h.OK && h.VerifyVersion != VerifyVersion {
		log.Printf("lab: helper has verify version %d, Go has %d", h.VerifyVersion, VerifyVersion)
	}
	return h.OK
}

// Start makes sure the helper runs and answers /healthz.
func (c *Client) Start(ctx context.Context) error {
	c.start.Lock()
	defer c.start.Unlock()
	if c.healthy(ctx) {
		// Ours, or one left from an earlier run of the app on the same port.
		return nil
	}
	c.state.Lock()
	if !c.running {
		cmd := exec.Command(c.node, c.script)
		cmd.Env = c.env
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		stdin, err := cmd.StdinPipe()
		if err != nil {
			c.state.Unlock()
			return err
		}
		if err := cmd.Start(); err != nil {
			c.state.Unlock()
			return fmt.Errorf("lab: start %s %s: %w", c.node, c.script, err)
		}
		exited := make(chan struct{})
		c.cmd, c.stdin, c.running, c.exited = cmd, stdin, true, exited
		go func() {
			defer close(exited)
			err := cmd.Wait()
			log.Printf("lab: helper stopped: %v", err)
			c.state.Lock()
			if c.cmd == cmd {
				c.running, c.cmd = false, nil
			}
			c.state.Unlock()
		}()
	}
	exited := c.exited
	c.state.Unlock()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if c.healthy(ctx) {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-exited:
			return errors.New("lab: the helper exited while starting (see its log)")
		case <-time.After(200 * time.Millisecond):
		}
	}
	return errors.New("lab: helper did not answer /healthz in 30 s")
}

// Close stops the helper.
func (c *Client) Close() error {
	c.state.Lock()
	defer c.state.Unlock()
	if c.cmd == nil {
		return nil
	}
	_ = c.stdin.Close()
	if c.cmd.Process != nil {
		_ = c.cmd.Process.Kill()
	}
	c.cmd, c.running = nil, false
	return nil
}

// Busy says whether a check is using the lab. False when the helper is not running.
// It never starts the helper.
func (c *Client) Busy(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, c.url("/busy"), nil)
	res, err := c.http.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	var b struct {
		Busy bool `json:"busy"`
	}
	_ = json.NewDecoder(res.Body).Decode(&b)
	return b.Busy
}

func (c *Client) post(ctx context.Context, path string, body any) (*http.Response, error) {
	if err := c.Start(ctx); err != nil {
		return nil, err
	}
	b, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url(path), bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("content-type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("lab: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 2000))
		res.Body.Close()
		return nil, fmt.Errorf("lab: HTTP %d %s", res.StatusCode, msg)
	}
	return res, nil
}

// Run runs one script as user (root, user, ...) in a fresh lab VM.
func (c *Client) Run(ctx context.Context, script, user string) (Res, error) {
	var r Res
	res, err := c.post(ctx, "/run", map[string]any{"script": script, "user": user})
	if err != nil {
		return r, err
	}
	defer res.Body.Close()
	err = json.NewDecoder(res.Body).Decode(&r)
	return r, err
}

// Verify runs every exercise and example of wb in fresh lab VMs (see
// lab/server.mjs for the rules). The real example outputs are written into
// wb's example sections, like verify.ts did.
func (c *Client) Verify(ctx context.Context, wb *workbook.Workbook, ev Events) (*Result, error) {
	body := map[string]any{"workbook": wb}
	if IsOracle(ctx) {
		if !c.Oracle.Enabled() {
			return nil, ErrNoOracle
		}
		// One fresh account per VM the helper starts: one per exercise, one
		// for all of them together, one for the examples.
		n, ex := 0, 0
		for _, s := range wb.Sections {
			switch s.Type {
			case "exercise":
				n++
			case "example":
				ex = 1
			}
		}
		if wb.Challenge != nil {
			n++
		}
		if n > 1 {
			n++
		}
		accounts, done, err := c.Oracle.Temp(ctx, n+ex)
		if err != nil {
			return nil, err
		}
		defer done()
		body["oracle"] = map[string]any{"accounts": accounts, "net": c.NetURL}
	}
	res, err := c.post(ctx, "/verify", body)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	sc := bufio.NewScanner(res.Body)
	sc.Buffer(make([]byte, 64*1024), 64*1024*1024)
	for sc.Scan() {
		var m struct {
			Log      *string `json:"log"`
			Progress *struct {
				Step    string `json:"step"`
				Current int    `json:"current"`
				Total   int    `json:"total"`
				Label   string `json:"label"`
			} `json:"progress"`
			Result *struct {
				Result
				Outputs []*string `json:"outputs"`
			} `json:"result"`
			Error *string `json:"error"`
		}
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			continue
		}
		switch {
		case m.Log != nil:
			if ev.Log != nil {
				ev.Log(*m.Log)
			}
		case m.Progress != nil:
			if ev.Progress != nil {
				ev.Progress(m.Progress.Step, m.Progress.Current, m.Progress.Total, m.Progress.Label)
			}
		case m.Error != nil:
			return nil, errors.New("lab: " + *m.Error)
		case m.Result != nil:
			for i, o := range m.Result.Outputs {
				if o != nil && i < len(wb.Sections) && wb.Sections[i].Type == "example" {
					s := *o
					wb.Sections[i].Output = &s
				}
			}
			r := m.Result.Result
			if r.Failures == nil {
				r.Failures = []Failure{}
			}
			return &r, nil
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("lab: %w", err)
	}
	return nil, errors.New("lab: the helper ended without a result")
}
