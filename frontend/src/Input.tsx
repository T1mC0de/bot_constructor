import { useId, useState } from "react";
import type { InputHTMLAttributes } from "react";

export function Input({
  validate,
  onChange,
  onBlur,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & {
  validate?: (value: string) => string;
}) {
  const id = useId();
  const [error, setError] = useState("");
  function message(input: HTMLInputElement) {
    if (input.required && !input.value.trim()) return "Заполните это поле.";
    if (validate) return validate(input.value);
    if (input.validity.typeMismatch && input.type === "email")
      return "Введите почту в формате name@example.ru.";
    if (input.validity.patternMismatch && input.inputMode === "numeric")
      return "Введите шесть цифр из письма.";
    if (input.validity.patternMismatch)
      return "Проверьте формат введённых данных.";
    if (input.validity.tooShort)
      return `Введите не менее ${input.minLength} символов.`;
    return "";
  }
  return (
    <>
      <input
        {...props}
        aria-invalid={Boolean(error)}
        aria-describedby={
          [props["aria-describedby"], error ? id : ""]
            .filter(Boolean)
            .join(" ") || undefined
        }
        onInvalid={(event) => {
          event.preventDefault();
          setError(
            message(event.currentTarget) || "Проверьте введённые данные.",
          );
        }}
        onBlur={(event) => {
          setError(message(event.currentTarget));
          onBlur?.(event);
        }}
        onChange={(event) => {
          event.currentTarget.setCustomValidity("");
          const next = message(event.currentTarget);
          event.currentTarget.setCustomValidity(next);
          if (error) setError(next);
          onChange?.(event);
        }}
      />
      {error && (
        <span id={id} className="field-error" role="alert">
          {error}
        </span>
      )}
    </>
  );
}
