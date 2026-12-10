import { GlobalRegistrator } from "@happy-dom/global-registrator";
import { loadTests } from "./testload.ts";

// The triage verdict's DOM tests in a process of their own (alert-triage.dom.test.tsx).
GlobalRegistrator.register({ url: "http://localhost:5173/" });
await loadTests(["/src/alert-triage.dom.test.tsx"]);
