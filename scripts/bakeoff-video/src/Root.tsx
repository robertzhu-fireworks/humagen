import "@fontsource/ibm-plex-sans/latin-400.css";
import "@fontsource/ibm-plex-sans/latin-600.css";
import { Composition } from "remotion";
import { Product } from "./Product";

export const Root = () => (
  <Composition
    id="HumagenProduct"
    component={Product}
    width={1920}
    height={1080}
    fps={30}
    durationInFrames={600}
  />
);
