<script lang="ts">
	import QuizRunner from '$lib/components/QuizRunner.svelte';
	import { useDay } from '$lib/day.svelte';
	import { t } from '$lib/i18n';
	let { data } = $props();
	const T = $derived(t(data.lang));
	const day = useDay();
</script>

<svelte:head><title>{T.stepQuiz} · {T.day} {data.day.day}: {data.wb.title}</title></svelte:head>

{#if !day.quizzes.length}
	<p class="muted">{T.noQuiz}</p>
{:else}
	{#if !day.quizFinished}<p class="intro">{T.quizIntro(day.quizzes.length)}</p>{/if}
	<QuizRunner {day} lang={data.lang} />
{/if}

<style>
	.intro {
		color: var(--ink-2);
		margin: 0 0 1.2rem;
	}
</style>
