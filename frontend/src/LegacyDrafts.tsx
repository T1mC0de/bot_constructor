import { useState } from "react";
import { CabinetAPI } from "./cabinet.ts";
import type { Bot } from "./cabinet.ts";
import { ApiError } from "./api.ts";
import type { Survey } from "./api.ts";
import { validateSurvey } from "./validation.ts";
import { Failure } from "./ui.tsx";

interface LegacyDraft {
  id: string;
  name: string;
  survey: Survey;
}
const draftKey = "botconstructor-drafts-v1";
const importsKey = "botconstructor-imports-v2";
function readDrafts(): LegacyDraft[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(draftKey) || "[]");
    if (!Array.isArray(value)) return [];
    return value.filter(
      (draft): draft is LegacyDraft =>
        draft &&
        typeof draft.id === "string" &&
        typeof draft.name === "string" &&
        typeof draft.survey?.greeting === "string" &&
        Array.isArray(draft.survey.questions) &&
        draft.survey.questions.every(
          (question: { id?: unknown; text?: unknown; options?: unknown }) =>
            typeof question.id === "string" &&
            typeof question.text === "string" &&
            (question.options === undefined ||
              (Array.isArray(question.options) &&
                question.options.every(
                  (option) => typeof option === "string",
                ))),
        ),
    );
  } catch {
    return [];
  }
}
function readImports(): Record<string, string> {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(importsKey) || "{}");
    if (!value || typeof value !== "object" || Array.isArray(value)) return {};
    return Object.fromEntries(
      Object.entries(value).filter(
        (entry): entry is [string, string] => typeof entry[1] === "string",
      ),
    );
  } catch {
    return {};
  }
}
export default function LegacyDrafts({
  api,
  userId,
  onImported,
}: {
  api: CabinetAPI;
  userId: string;
  onImported: () => void;
}) {
  const [drafts, setDrafts] = useState(readDrafts);
  const [imports, setImports] = useState(readImports);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState<unknown>();
  async function importDraft(draft: LegacyDraft) {
    setBusy(draft.id);
    setError(undefined);
    try {
      const invalid = validateSurvey(draft.survey);
      if (invalid.length)
        throw new Error(
          "В старом черновике нужно исправить данные: " +
            invalid.map((item) => item.message).join(". ") +
            ". Скачайте его, чтобы сохранить тексты.",
        );
      const key = userId + ":" + draft.id;
      let bot: Bot | undefined;
      if (imports[key]) {
        try {
          bot = await api.bot(imports[key]);
        } catch (failure) {
          if (!(failure instanceof ApiError && failure.status === 404))
            throw failure;
        }
      }
      if (!bot) {
        bot = await api.createBot(
          Array.from(draft.name).slice(0, 64).join("") || "Мой бот",
          "orders",
        );
        const nextImports = { ...imports, [key]: bot.id };
        setImports(nextImports);
        localStorage.setItem(importsKey, JSON.stringify(nextImports));
      }
      await api.saveSurvey(bot.id, draft.survey, bot.revision);
      const next = drafts.filter((item) => item.id !== draft.id);
      localStorage.setItem(draftKey, JSON.stringify(next));
      setDrafts(next);
      onImported();
    } catch (failure) {
      setError(failure);
      onImported();
    } finally {
      setBusy("");
    }
  }
  if (!drafts.length) return null;
  return (
    <section className="ui-card legacy-drafts">
      <h2>Черновики из прежней версии</h2>
      <p>
        Они сохранены в этом браузере. Перенесите нужные в свой аккаунт, чтобы
        продолжить настройку.
      </p>
      {drafts.map((draft) => (
        <div className="action-row" key={draft.id}>
          <strong>{draft.name}</strong>
          <button
            disabled={Boolean(busy)}
            onClick={() => void importDraft(draft)}
          >
            {busy === draft.id ? "Переносим…" : "Перенести в аккаунт"}
          </button>
          <a
            download="bot-draft.json"
            href={
              "data:application/json;charset=utf-8," +
              encodeURIComponent(JSON.stringify(draft.survey, null, 2))
            }
          >
            Скачать вопросы
          </a>
        </div>
      ))}
      {error !== undefined && <Failure error={error} />}
    </section>
  );
}
