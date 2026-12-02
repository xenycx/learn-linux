<script lang="ts">
	let { data } = $props();
	let lang = $state(Object.keys(data.day.workbook ?? {})[0] ?? 'en');
</script>

<a class="muted" href="/admin/courses/{data.day.courseId}">← Course</a>
<h1>Day {data.day.day}: {data.day.plan.title}</h1>
<p>
	{#each Object.keys(data.day.workbook ?? {}) as l (l)}<button class:ghost={lang !== l} class="small" onclick={() => (lang = l)}>{l}</button> {/each}
</p>
<h2>Verification</h2>
<pre>{JSON.stringify(data.day.verification, null, 2)}</pre>
<h2>Workbook ({lang})</h2>
<pre>{JSON.stringify(data.day.workbook?.[lang], null, 2)}</pre>
<h2>Plan</h2>
<pre>{JSON.stringify(data.day.plan, null, 2)}</pre>

<style>
	pre {
		max-height: 600px;
		font-size: 0.78rem;
		white-space: pre-wrap;
	}
</style>
