# How the benchmark works

`main.go` reads flags or prompts, validates the maximum, and runs one unmeasured warm-up. A failed warm-up stops the test. `measure` launches C goroutines, waits for all responses, then repeats once. C increases by one after each successful pair of bursts. The server decides how many requests actually run in parallel. Queued time counts toward latency.

`stream.go` sends one HTTP POST per request to `/v1/chat/completions`. Each prompt starts with a different test number and asks the model to count. Temperature is zero and generation is capped at 24 tokens. There is no conversation history, tool schema or local tokenizer.

`readStream` reads the server-sent events one data line at a time. A chunk may contain part of a token or several tokens. Empty role updates are ignored. The client timestamps nonempty content or reasoning and takes the token count from the final usage record.

| Column | Calculation |
| --- | --- |
| TTFT | First output event minus request start |
| ITL | (Last output event − first output event) / (completion tokens − 1), when both counts exceed one |
| Total | Time from request start to the stream's [DONE] marker |
| Err | Failed requests / attempted requests × 100 |
| Overlap | Bursts where all successful output intervals intersect, out of bursts where each request had at least two output events |
| tok/s | Successful completion tokens / elapsed seconds across both bursts |

Overlap is based on client-observed first and last output timestamps. Server logs can confirm the configured slots. Timings are client observations. Buffering, hidden tokens and network overhead affect them. ITL is a per-request estimate averaged across measurable streams. A dash means unavailable. The throughput graph scales to the highest measured tok/s in that run.

A failed HTTP request, timeout, malformed data event, server error, missing output, missing positive usage, missing [DONE] or a finish reason other than stop or length counts as a failure. The benchmark checks delivery, not answer quality. It completes the current burst and stops on any failure. It never retries.

The suggested level starts at 1. Every request must succeed with measurable ITL. Mean TTFT must stay within the larger of 250 ms and twice the baseline. Mean ITL must stay within twice the baseline. A higher level replaces the current pick only if throughput improves by more than 5%. These thresholds are classroom heuristics. Two bursts are too few for reliable tail percentiles.

## Limits

Loopback HTTP only, no redirects or proxy, 1 MiB per stream, 30 seconds per request and 90 seconds overall. A maximum of 8 means at most 73 requests including warm-up, or 1,752 requested output tokens. The interactive default is 2. This bounds client load. Server memory depends on model size, context allocation and scheduler configuration. Start at 1 on constrained machines. The CLI leaves server and model lifetime to the operator.
