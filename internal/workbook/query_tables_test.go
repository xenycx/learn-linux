package workbook

import (
	"reflect"
	"testing"
)

func TestQueryTables(t *testing.T) {
	setup := `sqlplus -s -l "$ORA_USER/$ORA_PASS@lab" <<'SQL'
DROP TABLE IF EXISTS customers_e2 PURGE;
CREATE TABLE customers_e2 (
  customer_id NUMBER PRIMARY KEY,
  first_name  VARCHAR2(30),
  last_name   VARCHAR2(30),
  price       NUMBER(8,2),
  CONSTRAINT c_ck CHECK (price > 0)
);
CREATE TABLE orders_x (id NUMBER, customer_id NUMBER);
CREATE TABLE unused (a NUMBER);
CREATE TABLE copy_x AS SELECT * FROM orders_x;
SQL`
	got := QueryTables("SELECT c.first_name FROM orders_x o JOIN Customers_E2 c ON c.customer_id = o.customer_id -- unused\nUNION SELECT 'x' FROM copy_x", setup)
	want := []Table{
		{Name: "orders_x", Cols: []string{"id", "customer_id"}},
		{Name: "customers_e2", Cols: []string{"customer_id", "first_name", "last_name", "price"}},
		{Name: "copy_x"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if n := QueryTables("SELECT table_name FROM user_tables", setup); len(n) != 0 {
		t.Fatalf("built-in views should not show: %+v", n)
	}
}

func TestCompareRows(t *testing.T) {
	a := []string{`"Nino",1`, `"Ana",2`}
	b := []string{`"Ana",2`, `"Nino",1`}
	for _, c := range []struct {
		got, want []string
		ordered   bool
		ok        bool
		why       string
	}{
		{a, a, true, true, ""},
		{b, a, false, true, ""},
		{b, a, true, false, "order"},
		{a[:1], a, false, false, "count"},
		{[]string{`"Nino",1`, `"Ana",3`}, a, false, false, "values"},
		{[]string{`1`}, []string{`"1"`}, false, false, "values"},
	} {
		v := CompareRows(c.got, c.want, c.ordered)
		if v.OK != c.ok || v.Why != c.why {
			t.Errorf("%v vs %v ordered=%v: got %+v", c.got, c.want, c.ordered, v)
		}
	}
}
