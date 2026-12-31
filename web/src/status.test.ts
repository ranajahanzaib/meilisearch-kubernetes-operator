import { describe, expect, it } from "vitest";
import { isReady } from "./status";
describe("readiness", () => {
  it("requires a true Ready condition", () => {
    expect(isReady()).toBe(false);
    expect(isReady([{ type: "Ready", status: "False" }])).toBe(false);
    expect(isReady([{ type: "Ready", status: "True" }])).toBe(true);
  });
});
