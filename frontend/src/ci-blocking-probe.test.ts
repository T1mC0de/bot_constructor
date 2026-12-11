import { expect, test } from 'vitest'

test('intentional failure for required-check verification', () => {
  expect('observed').toBe('deliberately different expected value')
})
