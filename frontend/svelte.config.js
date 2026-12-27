import { vitePreprocess } from "@sveltejs/vite-plugin-svelte";

export default {
  preprocess: vitePreprocess(),
  compilerOptions: {
    // kitbash is copied source that we do not edit, and it still uses syntax newer Svelte versions deprecate.
    warningFilter: (warning) => !warning.filename?.includes("src/kitbash/"),
  },
};
