import { test } from "vitest";
import { createFakeCore } from "../fake-core/core.ts";
import { parseSse, type CoreEvent } from "../src/core-client.ts";
import {
  initialViewState,
  messageRows,
  reduce,
  type Sent,
} from "../src/view-state.ts";

// The main path: one message in, its reply rows out, through the fake core,
// the event stream, the parser and the reducer. It uses only the APIs that
// main already has, so the bench gate can run the same file on the merge base.
test("main path", async ({ bench }) => {
  const registration = bench("a message becomes its reply rows", async () => {
    const core = createFakeCore();
    const posted = await core.fetch(
      new Request("http://core/v1/threads/t/runs", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ messageId: "m1", text: "hi" }),
      }),
    );
    if (posted.status !== 202) throw new Error("The run was not accepted.");
    const stream = await core.fetch(
      new Request("http://core/v1/threads/t/events"),
    );
    if (stream.body === null) throw new Error("The stream has no body.");
    let state = initialViewState;
    const audioUrl = (id: string) => `/v1/audio/${id}`;
    for await (const message of parseSse(stream.body)) {
      const event = JSON.parse(message.data) as CoreEvent;
      state = reduce(state, { kind: "event", event, audioUrl });
      if (event.type === "RUN_FINISHED") break;
    }
    const sent: Sent = { runId: "run-1", at: 0, text: "hi" };
    messageRows([sent], state.replies);
  });
  await registration.run();
});
