import eslint from "@eslint/js";
import eslintComments from "@eslint-community/eslint-plugin-eslint-comments";
import tseslint from "typescript-eslint";

export default tseslint.config(
  {
    ignores: ["dist/", "node_modules/"],
  },
  eslint.configs.recommended,
  ...tseslint.configs.strictTypeChecked,
  ...tseslint.configs.stylisticTypeChecked,
  {
    files: ["**/*.{ts,tsx}"],
    languageOptions: {
      parserOptions: {
        projectService: true,
        tsconfigRootDir: import.meta.dirname,
      },
    },
  },
  {
    // This folder holds no JavaScript source, only this config file. The
    // type-checked rules need a TypeScript project, so they stay on the
    // TypeScript files only.
    files: ["**/*.{js,mjs,cjs}"],
    ...tseslint.configs.disableTypeChecked,
  },
  {
    plugins: {
      "@eslint-community/eslint-comments": eslintComments,
    },
    rules: {
      // Every eslint-disable must say which rule and why, on the same line.
      "@eslint-community/eslint-comments/require-description": "error",
      // An eslint-disable must name at least one rule, and must pair with an enable.
      "@eslint-community/eslint-comments/no-unlimited-disable": "error",
      "@eslint-community/eslint-comments/disable-enable-pair": "error",
    },
  },
);
