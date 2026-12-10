import { GlobalRegistrator } from "@happy-dom/global-registrator";
import { loadTests } from "./testload.ts";

// RFC 0019 slice 4 in the console, in a process of its own: the agents list
// keeps each agent's job in one module that every picker reads.
GlobalRegistrator.register({ url: "http://localhost:5173/" });
await loadTests(["/src/crew.dom.test.tsx"]);
