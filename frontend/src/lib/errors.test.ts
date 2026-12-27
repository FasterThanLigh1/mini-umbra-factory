import { expect, test } from "vitest";
import { messageOf } from "./errors";

test("starts with a capital letter", () => {
  expect(messageOf(new Error("no such folder"))).toBe("No such folder");
});

test("leaves a file name at the start as it is", () => {
  expect(messageOf(new Error("deploy.md changed"))).toBe("deploy.md changed");
  expect(messageOf(new Error("goals.json: no goals"))).toBe("goals.json: no goals");
});
