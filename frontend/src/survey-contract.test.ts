import { expect, test } from "vitest";
import cases from "./test/survey-cases.json";
import { validateSurvey } from "./validation.ts";

test.each(cases)("survey contract: $name", ({ survey, fields }) => {
  expect(validateSurvey(survey).map((error) => error.field)).toEqual(fields);
});
