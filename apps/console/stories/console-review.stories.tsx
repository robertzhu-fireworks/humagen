import type { Meta, StoryObj } from "@storybook/react-vite";
import { ConsoleReview } from "./console-review.tsx";

const meta = {
  title: "Humagen/Live comparison",
  component: ConsoleReview,
  parameters: { layout: "fullscreen" },
  args: { reference: "approval", route: "/messages/:approval" },
} satisfies Meta<typeof ConsoleReview>;
export default meta;
type Story = StoryObj<typeof meta>;

export const FileApproval: Story = {};
export const YesOrNoQuestion: Story = { args: { route: "/messages/:choice" } };
export const WrittenReply: Story = { args: { route: "/messages/:reply" } };
export const ComposerControls: Story = {};
export const AgentActivity: Story = {
  args: { reference: "activity", route: "/messages/:session?panel=steps" },
};
export const Workbench: Story = {
  args: { reference: "layout", route: "/messages/:session?panel=details&bench=changes" },
};
export const WorkspaceControls: Story = {
  args: { reference: "stop", route: "/agent-controls" },
};
export const UnavailableArtifact: Story = {
  args: { reference: "layout", route: "/artifacts/no-such-artifact" },
};
export const AgentAssignments: Story = {
  args: { reference: "layout", route: "/settings/workspace" },
};
