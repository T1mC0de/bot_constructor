import { useEffect, useState } from "react";
import type { FormEvent } from "react";
import { ApiError, errorMessage, getSurvey, saveSurvey } from "./api.ts";
import type { FieldError, Survey } from "./api.ts";
import {
  MAX_GREETING_LEN,
  MAX_QUESTIONS,
  charCount,
  validateSurvey,
} from "./validation.ts";

// QuestionDraft is a question being edited. key identifies it while questions
// are moved around, so React keeps the inputs and the errors stay with it.
interface QuestionDraft {
  key: number;
  id: string;
  text: string;
  options?: string[];
}

let lastKey = 0;

function newQuestionID(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join(
    "",
  );
}

function newDraft(id = newQuestionID(), text = ""): QuestionDraft {
  lastKey += 1;
  return { key: lastKey, id, text };
}

function draftsOf(survey: Survey | null): QuestionDraft[] {
  if (survey === null || survey.questions.length === 0) {
    return [newDraft()];
  }
  return survey.questions.map((q) => ({
    ...newDraft(q.id, q.text),
    options: q.options,
  }));
}

// Errors are the field errors of the last save attempt, grouped by where they
// are shown. Errors of a question are keyed by QuestionDraft.key, not by index.
interface Errors {
  general: string[];
  greeting: string[];
  questions: string[];
  text: Record<number, string[]>;
  options: Record<number, string[]>;
}

const noErrors: Errors = {
  general: [],
  greeting: [],
  questions: [],
  text: {},
  options: {},
};

const QUESTION_FIELD = /^questions\[(\d+)\]\.(id|text|options)$/;

function groupErrors(list: FieldError[], questions: QuestionDraft[]): Errors {
  const errs: Errors = {
    general: [],
    greeting: [],
    questions: [],
    text: {},
    options: {},
  };
  for (const { field, message } of list) {
    const m = field === undefined ? null : QUESTION_FIELD.exec(field);
    const q = m === null ? undefined : questions[Number(m[1])];
    if (field === "greeting" || field === "questions") {
      errs[field].push(message);
    } else if (m !== null && q !== undefined) {
      if (m[2] === "text" || m[2] === "options") {
        const field = m[2] as "text" | "options";
        errs[field][q.key] = [...(errs[field][q.key] ?? []), message];
      } else {
        errs.general.push(
          `Не удалось сохранить вопрос №${Number(m[1]) + 1}. Удалите его и добавьте заново с тем же текстом.`,
        );
      }
    } else {
      errs.general.push(field === undefined ? message : `${field}: ${message}`);
    }
  }
  return errs;
}

const INVALID_FORM = "Анкета содержит ошибки — исправьте отмеченные поля.";

type LoadState =
  | { state: "loading" }
  | { state: "ready" }
  | { state: "error"; message: string };

export default function SurveyEditor({
  initial,
  onSave,
  onDirtyChange,
}: {
  initial?: Survey;
  onSave?: (survey: Survey) => Promise<Survey>;
  onDirtyChange?: (dirty: boolean) => void;
} = {}) {
  const [load, setLoad] = useState<LoadState>({ state: "loading" });
  const [attempt, setAttempt] = useState(0);
  const [greeting, setGreeting] = useState("");
  const [questions, setQuestions] = useState<QuestionDraft[]>([]);
  const [errors, setErrors] = useState<Errors>(noErrors);
  const [formError, setFormError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let ignore = false;
    const loading = initial ? Promise.resolve(initial) : getSurvey();
    loading.then(
      (survey) => {
        if (ignore) return;
        setGreeting(survey?.greeting ?? "");
        setQuestions(draftsOf(survey));
        setLoad({ state: "ready" });
      },
      (err: unknown) => {
        if (!ignore) setLoad({ state: "error", message: errorMessage(err) });
      },
    );
    return () => {
      ignore = true;
    };
  }, [attempt, initial]);

  function retry() {
    setLoad({ state: "loading" });
    setAttempt((n) => n + 1);
  }

  function changeGreeting(value: string) {
    onDirtyChange?.(true);
    setGreeting(value);
    setErrors((e) => ({ ...e, greeting: [] }));
    setNotice(null);
  }

  function changeQuestion(key: number, text: string) {
    onDirtyChange?.(true);
    setQuestions((qs) => qs.map((q) => (q.key === key ? { ...q, text } : q)));
    setErrors((e) => ({ ...e, text: { ...e.text, [key]: [] } }));
    setNotice(null);
  }

  // reorder replaces the list after adding, removing or moving a question.
  // The error about the number of questions may no longer hold, so it goes.
  function reorder(next: QuestionDraft[]) {
    onDirtyChange?.(true);
    setQuestions(next);
    setErrors((e) => ({ ...e, questions: [] }));
    setNotice(null);
  }

  function move(index: number, delta: -1 | 1) {
    const next = [...questions];
    [next[index], next[index + delta]] = [next[index + delta], next[index]];
    reorder(next);
  }

  function showErrors(list: FieldError[]) {
    setErrors(groupErrors(list, questions));
    setFormError(INVALID_FORM);
  }

  async function save(e: FormEvent) {
    e.preventDefault();
    const survey: Survey = {
      greeting,
      questions: questions.map(({ id, text, options }) => ({
        id: onSave && !id ? crypto.randomUUID().replaceAll("-", "") : id,
        text,
        ...(options?.length ? { options } : {}),
      })),
    };
    setNotice(null);

    const invalid = validateSurvey(survey);
    if (invalid.length > 0) {
      showErrors(invalid);
      return;
    }

    setSaving(true);
    try {
      const saved = onSave ? await onSave(survey) : await saveSurvey(survey);
      onDirtyChange?.(false);
      setGreeting(saved.greeting);
      setQuestions(draftsOf(saved));
      setErrors(noErrors);
      setFormError(null);
      setNotice("Анкета сохранена");
    } catch (err) {
      if (err instanceof ApiError && err.details.length > 0) {
        showErrors(err.details);
      } else {
        setErrors(noErrors);
        setFormError(`Не удалось сохранить анкету: ${errorMessage(err)}`);
      }
    } finally {
      setSaving(false);
    }
  }

  if (load.state === "loading") {
    return (
      <p className="status ui-loading" role="status">
        Загрузка…
      </p>
    );
  }
  if (load.state === "error") {
    return (
      <div className="status">
        <p className="error" role="alert">
          Не удалось загрузить анкету: {load.message}
        </p>
        <button type="button" onClick={retry}>
          Повторить
        </button>
      </div>
    );
  }

  const greetingLen = charCount(greeting.trim());

  return (
    <form className="survey" onSubmit={save}>
      <header className="survey-heading">
        <h2>Анкета для покупателей</h2>
        <p className="hint">
          Настройте приветствие и вопросы, которые бот задаст покупателю.
        </p>
      </header>
      {formError !== null && (
        <div className="form-error" role="alert">
          <p>{formError}</p>
          {errors.general.length > 0 && (
            <ul>
              {errors.general.map((msg, i) => (
                <li key={i}>{msg}</li>
              ))}
            </ul>
          )}
        </div>
      )}

      <fieldset disabled={saving}>
        <div className="ui-card field">
          <label htmlFor="greeting">Приветствие</label>
          <textarea
            id="greeting"
            rows={4}
            value={greeting}
            aria-invalid={errors.greeting.length > 0}
            aria-describedby={
              errors.greeting.length > 0 ? "greeting-errors" : undefined
            }
            onChange={(e) => changeGreeting(e.target.value)}
          />
          <span
            className={
              greetingLen > MAX_GREETING_LEN ? "counter over" : "counter"
            }
          >
            {greetingLen} / {MAX_GREETING_LEN}
          </span>
          <FieldErrors id="greeting-errors" messages={errors.greeting} />
        </div>

        <h3 id="questions-title">Вопросы</h3>
        <p className="hint">Бот задаёт вопросы в указанном порядке.</p>
        <FieldErrors messages={errors.questions} />

        <ol className="questions" aria-labelledby="questions-title">
          {questions.map((q, i) => {
            const textErrors = errors.text[q.key] ?? [];
            return (
              <li key={q.key} className="ui-card question">
                <div className="field">
                  <label htmlFor={`q${q.key}-text`}>Текст</label>
                  <input
                    id={`q${q.key}-text`}
                    value={q.text}
                    aria-invalid={textErrors.length > 0}
                    aria-describedby={
                      textErrors.length > 0
                        ? `q${q.key}-text-errors`
                        : undefined
                    }
                    onChange={(e) => changeQuestion(q.key, e.target.value)}
                  />
                  <FieldErrors
                    id={`q${q.key}-text-errors`}
                    messages={textErrors}
                  />
                </div>
                <label className="field">
                  Кнопки ответа · необязательно
                  <textarea
                    rows={2}
                    placeholder="Каждая кнопка с новой строки"
                    aria-label="Кнопки ответа · необязательно"
                    aria-invalid={Boolean(errors.options[q.key]?.length)}
                    aria-describedby={
                      errors.options[q.key]?.length
                        ? `q${q.key}-options-errors`
                        : undefined
                    }
                    value={q.options?.join("\n") || ""}
                    onChange={(event) => {
                      onDirtyChange?.(true);
                      setErrors((current) => ({
                        ...current,
                        options: { ...current.options, [q.key]: [] },
                      }));
                      const options = event.target.value.split("\n");
                      setQuestions((current) =>
                        current.map((item) =>
                          item.key === q.key
                            ? {
                                ...item,
                                options:
                                  options.length === 1 && !options[0]
                                    ? undefined
                                    : options,
                              }
                            : item,
                        ),
                      );
                      setNotice(null);
                    }}
                  />
                  <FieldErrors
                    id={`q${q.key}-options-errors`}
                    messages={errors.options[q.key] || []}
                  />
                  <span className="hint">
                    До 10 кнопок, каждая до 100 символов. Клиент также может
                    написать ответ.
                  </span>
                </label>
                <div className="question-actions">
                  <button
                    type="button"
                    aria-label="Выше"
                    title="Выше"
                    disabled={i === 0}
                    onClick={() => move(i, -1)}
                  >
                    ↑
                  </button>
                  <button
                    type="button"
                    aria-label="Ниже"
                    title="Ниже"
                    disabled={i === questions.length - 1}
                    onClick={() => move(i, 1)}
                  >
                    ↓
                  </button>
                  <button
                    type="button"
                    onClick={() =>
                      reorder(questions.filter((other) => other.key !== q.key))
                    }
                  >
                    Удалить
                  </button>
                </div>
              </li>
            );
          })}
        </ol>

        <div className="form-actions">
          <button
            type="button"
            disabled={questions.length >= MAX_QUESTIONS}
            onClick={() => reorder([...questions, newDraft()])}
          >
            Добавить вопрос
          </button>
          <span className="hint">
            {questions.length} / {MAX_QUESTIONS}
          </span>
          <button type="submit" className="primary" aria-busy={saving}>
            {saving ? "Сохранение…" : "Сохранить"}
          </button>
        </div>
      </fieldset>

      {notice !== null && (
        <p className="notice" role="status">
          {notice}
        </p>
      )}
    </form>
  );
}

function FieldErrors({ id, messages }: { id?: string; messages: string[] }) {
  if (messages.length === 0) return null;

  return (
    <div id={id}>
      {messages.map((msg, i) => (
        <p key={i} className="field-error">
          {msg}
        </p>
      ))}
    </div>
  );
}
