import { GlobalRegistrator } from "@happy-dom/global-registrator";
import { loadTests } from "./testload.ts";

// The project gaps of the December 2026 register, in the console: Start From
// and Private in New Project, People by name, owners, Post Update and History,
// the ways on from an empty sheet, how a project stands and its Files, in a
// DOM process of their own.
GlobalRegistrator.register({ url: "http://localhost:5173/" });
await loadTests(["/src/project-gaps.dom.test.tsx"]);
