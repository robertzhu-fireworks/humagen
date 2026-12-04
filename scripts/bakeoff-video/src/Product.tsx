import type { ReactNode } from "react";
import {
  AbsoluteFill,
  CanvasImage,
  Easing,
  Interactive,
  interpolate,
  Sequence,
  staticFile,
  Track,
  useCurrentFrame,
  useVideoConfig,
} from "remotion";
import { HumagenMark } from "../../../packages/web/src/HumagenMark";

type Theme = "light" | "dark";

const palette = {
  light: { background: "#f7f7f7", ink: "#111111", muted: "#4b4b4b", border: "#d0d0d0" },
  dark: { background: "#161616", ink: "#ffffff", muted: "#cacaca", border: "#484848" },
};

function Scene({ children, theme }: { children: ReactNode; theme: Theme }) {
  const colors = palette[theme];

  return (
    <AbsoluteFill
      style={{
        fontFamily: "IBM Plex Sans, sans-serif",
        backgroundColor: colors.background,
        color: colors.ink,
        overflow: "hidden",
      }}
    >
      <div style={{ position: "absolute", left: 114, top: 105, display: "flex", alignItems: "center", gap: 8 }}>
        <HumagenMark size={34} />
        <span style={{ fontSize: 28, fontWeight: 600, letterSpacing: "-0.02em" }}>Humagen</span>
      </div>
      {children}
    </AbsoluteFill>
  );
}

function Message({ heading, detail, theme }: { heading: string; detail: string; theme: Theme }) {
  return (
    <div style={{ position: "absolute", left: 114, top: 360, width: 465 }}>
      <Interactive.H1
        name="Headline"
        style={{ margin: 0, fontSize: 86, lineHeight: 0.99, fontWeight: 600, letterSpacing: "-0.052em", textWrap: "balance" }}
      >
        {heading}
      </Interactive.H1>
      <Interactive.P
        name="Supporting copy"
        style={{ margin: "30px 0 0", fontSize: 35, lineHeight: 1.3, maxWidth: 420, color: palette[theme].muted }}
      >
        {detail}
      </Interactive.P>
    </div>
  );
}

function Screen({
  src,
  name,
  theme,
  left,
  top,
  width,
  height,
  delay = 0,
}: {
  src: string;
  name: string;
  theme: Theme;
  left: number;
  top: number;
  width: number;
  height: number;
  delay?: number;
}) {
  const frame = useCurrentFrame();
  const { fps } = useVideoConfig();

  return (
    <Interactive.Div
      name={name}
      style={{
        position: "absolute",
        left,
        top,
        width,
        height,
        overflow: "hidden",
        borderRadius: 14,
        border: `1px solid ${palette[theme].border}`,
        backgroundColor: palette[theme].background,
        boxShadow: theme === "dark" ? "0 24px 72px #00000080" : "0 20px 68px #0000001f",
        opacity: interpolate(frame, [delay * fps, (delay + 0.44) * fps], [0.72, 1], {
          extrapolateLeft: "clamp",
          extrapolateRight: "clamp",
        }),
        translate: interpolate(frame, [delay * fps, (delay + 0.82) * fps], ["0px 22px", "0px 0px"], {
          easing: Easing.bezier(0.2, 0.8, 0.2, 1),
          extrapolateLeft: "clamp",
          extrapolateRight: "clamp",
        }),
      }}
    >
      <CanvasImage
        name={name}
        src={staticFile(`baseline/${src}`)}
        width={width}
        height={height}
        fit="contain"
        maxRetries={0}
      />
    </Interactive.Div>
  );
}

function Sessions() {
  return (
    <Scene theme="light">
      <Message
        theme="light"
        heading="Find a session"
        detail="Filter by status, source, or project to find the work you need."
      />
      <Screen
        src="home-1280-light.png"
        name="Sessions list"
        theme="light"
        left={636}
        top={172}
        width={1168}
        height={730}
      />
    </Scene>
  );
}

function Session() {
  return (
    <Scene theme="dark">
      <Message
        theme="dark"
        heading="Continue the work"
        detail="Read the agent’s reply and follow up in the same session."
      />
      <Screen
        src="session-1280-dark.png"
        name="Session transcript and composer"
        theme="dark"
        left={636}
        top={172}
        width={1168}
        height={730}
      />
    </Scene>
  );
}

function Workspace() {
  return (
    <Scene theme="light">
      <Message
        theme="light"
        heading="Choose your agents"
        detail="Set which agents handle titles, memory, and alert triage."
      />
      <Screen
        src="settings-1280-light.png"
        name="Workspace settings"
        theme="light"
        left={611}
        top={161}
        width={1072}
        height={670}
      />
      <Screen
        src="settings-agents-390-dark.png"
        name="Triage setting on phone"
        theme="dark"
        left={1538}
        top={258}
        width={266}
        height={576}
        delay={0.26}
      />
    </Scene>
  );
}

export function Product() {
  const { fps } = useVideoConfig();

  return (
    <Track name="Product screens">
      <Sequence name="Sessions" durationInFrames={6 * fps}>
        <Sessions />
      </Sequence>
      <Sequence name="Session" from={6 * fps} durationInFrames={7 * fps} premountFor={0.5 * fps}>
        <Session />
      </Sequence>
      <Sequence name="Workspace" from={13 * fps} durationInFrames={7 * fps} premountFor={0.5 * fps}>
        <Workspace />
      </Sequence>
    </Track>
  );
}
