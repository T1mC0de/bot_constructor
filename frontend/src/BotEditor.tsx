import { Input } from "./Input.tsx";
import { useCallback, useEffect, useState } from "react";
import type { FormEvent } from "react";
import { ApiError } from "./api.ts";
import type { Survey } from "./api.ts";
import { CabinetAPI } from "./cabinet.ts";
import type { Bot } from "./cabinet.ts";
import type { Navigate } from "./Bots.tsx";
import SurveyEditor from "./SurveyEditor.tsx";
import { Failure, Loading } from "./ui.tsx";
import { useLoad } from "./useLoad.ts";

export default function BotEditor({
  api,
  id,
  navigate,
  onDirty,
}: {
  api: CabinetAPI;
  id: string;
  navigate: Navigate;
  onDirty: (dirty: boolean) => void;
}) {
  const load = useLoad(
    useCallback(async () => {
      const bot = await api.bot(id);
      const survey = await api.survey(id);
      return { bot, survey };
    }, [api, id]),
  );
  if (load.loading) return <Loading />;
  if (load.error !== undefined)
    return <Failure error={load.error} retry={load.reload} />;
  if (!load.data) return null;
  return (
    <EditorForm
      api={api}
      bot={load.data.bot}
      survey={load.data.survey}
      navigate={navigate}
      onDirty={onDirty}
      reload={load.reload}
    />
  );
}
function EditorForm({
  api,
  bot,
  survey,
  navigate,
  onDirty,
  reload,
}: {
  api: CabinetAPI;
  bot: Bot;
  survey: Survey;
  navigate: Navigate;
  onDirty: (dirty: boolean) => void;
  reload: () => void;
}) {
  const [name, setName] = useState(bot.name);
  const [savedName, setSavedName] = useState(bot.name);
  const [revision, setRevision] = useState(bot.revision);
  const [surveyDirty, setSurveyDirty] = useState(false);
  const [saving, setSaving] = useState(false);
  const [conflict, setConflict] = useState(false);
  const [error, setError] = useState<unknown>();
  const [notice, setNotice] = useState("");
  const dirty = surveyDirty || name !== savedName;
  useEffect(() => {
    onDirty(dirty);
    return () => onDirty(false);
  }, [dirty, onDirty]);
  async function rename(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError(undefined);
    setNotice("");
    try {
      const result = await api.renameBot(bot.id, name.trim());
      setName(result.name);
      setSavedName(result.name);
      setNotice("Название сохранено");
    } catch (failure) {
      setError(failure);
    } finally {
      setSaving(false);
    }
  }
  async function save(value: Survey) {
    try {
      const saved = await api.saveSurvey(bot.id, value, revision);
      setRevision((current) => current + 1);
      setConflict(false);
      return saved;
    } catch (failure) {
      if (failure instanceof ApiError && failure.status === 409)
        setConflict(true);
      throw failure;
    }
  }
  return (
    <>
      <h1>Что бот спросит у клиента</h1>
      <form className="rename-form" onSubmit={(event) => void rename(event)}>
        <label className="field">
          Название бота
          <Input
            required
            maxLength={64}
            value={name}
            disabled={saving}
            onChange={(event) => setName(event.target.value)}
          />
        </label>
        <button disabled={saving || name === savedName}>
          {saving ? "Сохранение…" : "Сохранить название"}
        </button>
      </form>
      {error !== undefined && <Failure error={error} />}
      {notice && (
        <p className="notice" role="status">
          {notice}
        </p>
      )}
      {conflict && (
        <div className="form-error" role="alert">
          <p>
            Анкету изменили в другом окне. Ваш текст остаётся в редакторе.
            Загрузите актуальную версию перед следующим сохранением.
          </p>
          <button
            onClick={() => {
              if (
                window.confirm(
                  "Заменить текст редактора актуальной анкетой с сервера?",
                )
              )
                reload();
            }}
          >
            Загрузить актуальную версию
          </button>
        </div>
      )}
      <SurveyEditor
        initial={survey}
        onSave={save}
        onDirtyChange={setSurveyDirty}
      />
      <button
        className="primary"
        disabled={dirty || saving}
        onClick={() => navigate("/bots/" + bot.id + "/connection")}
      >
        Дальше · подключить Telegram
      </button>
      {dirty && <p className="hint">Сохраните изменения, чтобы продолжить.</p>}
    </>
  );
}
