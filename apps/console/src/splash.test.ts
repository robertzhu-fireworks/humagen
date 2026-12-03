import { loadTests } from "./testload.ts";

// The splash a person with no role sees, rendered to markup with no DOM.
await loadTests(["/src/splash.test.tsx"]);
