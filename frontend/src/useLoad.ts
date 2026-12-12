import { useEffect, useState } from "react";

export function useLoad<T>(loader: () => Promise<T>) {
  const [attempt, setAttempt] = useState(0);
  const [result, setResult] = useState<{
    loader: typeof loader;
    attempt: number;
    data?: T;
    error?: unknown;
  }>();
  useEffect(() => {
    let ignore = false;
    loader().then(
      (data) => {
        if (!ignore) setResult({ loader, attempt, data });
      },
      (error) => {
        if (!ignore) setResult({ loader, attempt, error });
      },
    );
    return () => {
      ignore = true;
    };
  }, [loader, attempt]);
  const current =
    result?.loader === loader && result.attempt === attempt
      ? result
      : undefined;
  return {
    data: current?.data,
    error: current?.error,
    loading: current === undefined,
    reload: () => setAttempt((value) => value + 1),
  };
}
