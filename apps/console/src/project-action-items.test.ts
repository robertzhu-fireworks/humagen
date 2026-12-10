import { GlobalRegistrator } from "@happy-dom/global-registrator";
import { loadTests } from "./testload.ts";

// Action items' DOM tests in a process of their own (project-action-items.dom.test.tsx).
GlobalRegistrator.register({ url: "http://localhost:5173/" });
await loadTests(["/src/project-action-items.dom.test.tsx"]);
