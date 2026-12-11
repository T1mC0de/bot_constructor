const picker = document.querySelector('#scenario')
const editor = document.querySelector('#editor-fields')
const greeting = document.querySelector('#greeting')
const question = document.querySelector('#question-text')
const save = document.querySelector('#save')
const main = document.querySelector('main')
const sections = [...document.querySelectorAll('[data-show]')].map((element) => ({
  element,
  screens: element.dataset.show.split(' '),
}))
const tabs = document.querySelectorAll('.tab')
const sampleGreeting = greeting.value
const sampleQuestion = question.value

function show(screen) {
  picker.value = screen
  document.documentElement.dataset.screen = screen
  for (const { element, screens } of sections) {
    element.hidden = !screens.includes(screen)
  }

  const sectionName = screen.split('-')[0]
  for (const tab of tabs) {
    if (tab.dataset.go === sectionName) {
      tab.setAttribute('aria-current', 'page')
    } else {
      tab.removeAttribute('aria-current')
    }
  }

  const invalid = screen === 'editor-invalid'
  const saving = screen === 'editor-saving'
  const empty = screen === 'editor-empty'
  greeting.value = empty ? '' : sampleGreeting
  question.value = invalid ? '' : sampleQuestion
  question.setAttribute('aria-invalid', String(invalid))
  if (invalid) {
    question.setAttribute('aria-describedby', 'question-error')
  } else {
    question.removeAttribute('aria-describedby')
  }
  editor.disabled = saving
  save.disabled = empty
  save.setAttribute('aria-busy', String(saving))
  save.textContent = saving ? 'Сохранение…' : 'Сохранить анкету'
}

picker.addEventListener('change', () => show(picker.value))
document.addEventListener('click', (event) => {
  const button = event.target.closest('button[data-go]')
  if (button === null) return
  show(button.dataset.go)
  const heading = main.querySelector('.heading:not([hidden]) h1')
  heading.tabIndex = -1
  heading.focus()
})
document.querySelector('form').addEventListener('submit', (event) => {
  event.preventDefault()
  show(question.value.trim() ? 'editor-saved' : 'editor-invalid')
})
show(picker.value)
