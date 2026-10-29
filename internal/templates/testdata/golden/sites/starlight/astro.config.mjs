// Starlight starter written by `good-vibes init --site starlight`.
// Starlight reads the living docs folder through src/content.config.ts.
import { defineConfig } from "astro/config";
import starlight from "@astrojs/starlight";

export default defineConfig({
  integrations: [
    starlight({
      title: "good-vibes",
    }),
  ],
});
