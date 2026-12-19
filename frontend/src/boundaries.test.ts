import { afterEach, expect, test, vi } from "vitest";
import { request } from "./api.ts";
import { formatReceivedAt } from "./format.ts";
import limits from "./test/option-limits.json";
import { validateSurvey } from "./validation.ts";

function problems(options: string[], id = "q") {
  return validateSurvey({ greeting: "Hi", questions: [{ id, text: "?", options }] })
    .map((error) => error.field);
}

test.each(limits)("button of $length emoji after trimming", ({ length, valid }) => {
  expect(problems([" " + "🌷".repeat(length) + " "]))
    .toEqual(valid ? [] : ["questions[0].options"]);
});

test.each([0, 1, 10, 11])("button count %i", (n) => {
  const values = Array.from({ length: n }, (_, i) => String(i));
  expect(problems(values)).toEqual(n === 11 ? ["questions[0].options"] : []);
});

test.each(["\u200b", " \u2800 ", "\u3164", "\u0085", "\ufeff", "a\0", "\ud800"])(
  "invalid or invisible text %j across fields", (value) => {
    const errors = validateSurvey({
      greeting: value, questions: [{ id: "q", text: value, options: [value] }],
    });
    expect(errors.map((e) => e.field)).toEqual(["greeting", "questions[0].options", "questions[0].text"]);
  },
);

test("preserves joined emoji and detects duplicate choices after whitespace", () => {
  expect(problems(["👩‍💻", "👩"])).toEqual([]);
  expect(problems(["Да", "\u0085Да "])).toEqual(["questions[0].options"]);
});

test.each([0, 1, 32, 33])("internal ID of length %i", (length) => {
  expect(problems([], "a".repeat(length))).toEqual(
    length === 1 || length === 32 ? [] : ["questions[0].id"],
  );
});

test("date changes across the seller's day boundary", () => {
  expect(formatReceivedAt("2026-12-31T22:30:00Z", "Europe/Moscow"))
    .toMatch(/1 января 2027.*01:30/);
});

afterEach(() => vi.unstubAllGlobals());

test.each(["", "{", "<html>proxy</html>"])("rejects malformed successful response %j", async (body) => {
  vi.stubGlobal("fetch", async () => new Response(body));
  await expect(request("GET", "/api/v2/me")).rejects.toMatchObject({
    name: "ApiError", status: 200, message: expect.stringContaining("неполный ответ"),
  });
});

test("204 does not require JSON", async () => {
  vi.stubGlobal("fetch", async () => new Response(null, {status: 204}));
  await expect(request("DELETE", "/api/v2/auth/session")).resolves.toBeUndefined();
});
