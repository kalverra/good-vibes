// Reads docs/ as Starlight's docs collection. Front matter kept for
// good-vibes (id, type, summary, and so on) is ignored by Starlight.
import { defineCollection } from "astro:content";
import { docsSchema } from "@astrojs/starlight/schema";
import { glob } from "astro/loaders";

export const collections = {
  docs: defineCollection({
    loader: glob({ pattern: "**/*.md", base: "./docs" }),
    schema: docsSchema(),
  }),
};
