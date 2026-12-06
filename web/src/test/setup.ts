import "@testing-library/jest-dom/vitest";
import { cleanup } from "@testing-library/react";
import { afterEach } from "vitest";
import i18n from "@/i18n";

// Tests run in German: the expected texts in the tests are the German UI texts.
void i18n.changeLanguage("de");

// Vitest runs without globals, so Testing Library cannot register its
// automatic cleanup; unmount rendered components after each test here.
afterEach(() => {
  cleanup();
});
