import { GlobalRegistrator } from "@happy-dom/global-registrator";
import { loadTests } from "./testload.ts";

// Reach the person (RFC 0019): notification defaults, the browser's own
// notifications and zone, Alerts > Updates and People waiting, in a DOM
// process of their own.
GlobalRegistrator.register({ url: "http://localhost:5173/" });
await loadTests(["/src/reach.dom.test.tsx"]);
