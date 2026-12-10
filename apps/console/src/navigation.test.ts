import { GlobalRegistrator } from "@happy-dom/global-registrator";
import { loadTests } from "./testload.ts";

// Navigation's DOM tests in a process of their own (navigation.dom.test.tsx).
GlobalRegistrator.register({ url: "http://localhost:5173/" });
await loadTests(["/src/navigation.dom.test.tsx"]);
