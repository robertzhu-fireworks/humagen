import { slackClient as hostClient, type SlackClient } from "@humagen/slackhost";

/**
 * The sandbox's Slack: the shared host client from `@humagen/slackhost`, with
 * Slack's warnings printed, plus what only a test bench needs.
 */

export { type SlackClient, SlackError, uploadFile } from "@humagen/slackhost";

/** A client for one token that prints Slack's warnings. */
export function slackClient(token: string | undefined): SlackClient {
  return hostClient(token, { log: (line) => console.warn(`  ${line}`) });
}

/** blocks.validate, shared with the Slack app's tests: paced, deduplicated, retried. */
export { validateBlocks } from "@humagen/renderslack";

export interface SandboxEnv {
  botToken: string;
  appToken?: string;
  channel: string;
  /** The human who receives streams in the channel (required by chat.startStream in channels). */
  testUser?: string;
}

export function readEnv(): SandboxEnv {
  const botToken = process.env.SLACK_BOT_TOKEN;
  const channel = process.env.SLACK_CHANNEL;
  const missing = [!botToken && "SLACK_BOT_TOKEN", !channel && "SLACK_CHANNEL"].filter(Boolean);
  if (missing.length > 0) {
    throw new Error(
      `Missing ${missing.join(", ")}. Copy apps/slacksandbox/.envrc.local.example to the repo root as .envrc.local and run direnv allow.`,
    );
  }
  return {
    botToken: botToken as string,
    channel: channel as string,
    appToken: process.env.SLACK_APP_TOKEN,
    testUser: process.env.SLACK_TEST_USER,
  };
}
