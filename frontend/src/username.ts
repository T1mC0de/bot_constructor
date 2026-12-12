export function usernameError(value: string) {
  if (!value) return "Введите никнейм бота, например flowers_shop_bot.";
  if (!/^[A-Za-z][A-Za-z0-9_]*$/.test(value))
    return "Начните с латинской буквы. Используйте только латинские буквы, цифры и подчёркивания.";
  if (!/bot$/i.test(value))
    return "Добавьте bot в конце никнейма, например flowers_shop_bot.";
  if (value.length < 5 || value.length > 32)
    return "Никнейм должен содержать от 5 до 32 символов вместе с bot.";
  return "";
}
