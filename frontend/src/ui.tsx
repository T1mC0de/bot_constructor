import { errorMessage } from "./api.ts";
export function Loading() {
  return (
    <p className="status ui-loading" role="status">
      Загрузка…
    </p>
  );
}
export function Failure({
  error,
  retry,
}: {
  error: unknown;
  retry?: () => void;
}) {
  return (
    <div className="form-error" role="alert">
      <p>{errorMessage(error)}</p>
      {retry && <button onClick={retry}>Повторить</button>}
    </div>
  );
}
