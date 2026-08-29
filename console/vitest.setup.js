import "@testing-library/jest-dom/vitest";
import { afterEach } from "vitest";
import { cleanup } from "@testing-library/react";

// Vitest does not know to unmount a rendered component between tests unless
// told to; without this, the second test in this file saw both the first
// test's rendered rows and its own, and getByTestId started matching twice.
afterEach(cleanup);
