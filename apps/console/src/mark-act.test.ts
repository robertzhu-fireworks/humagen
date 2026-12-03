import { loadTests } from "./testload.ts";

// The mark's acts as drawn, rendered to markup with no DOM.
await loadTests(["/src/mark-act.test.tsx"]);
