import { groupedDraft, numericDraft, numericModel, numericCaret, numericConstraint, readNumericDraft, numericDisplayValue, numericStorageValue } from '~/utils/numeric-entry'

type EntryOptions = {
  modelValue?: unknown; min?: string | number; max?: string | number;
  step?: string | number; required?: boolean; asString?: boolean; scale?: number
}

export function useNumericEntry(props: EntryOptions, update: (value: number | string) => void) {
  const scale = computed(()=>props.scale || 1)
  const fractionDigits = computed(()=>props.step === 'any' ? 0 : (String(props.step ?? 1).split('.')[1]?.length || 0))
  const formatted = () => numericDraft(numericDisplayValue(props.modelValue, scale.value), fractionDigits.value)
  const display = ref(formatted())
  const focused = ref(false)
  const input = ref<HTMLInputElement>()
  const invalid = ref('')
  const decimal = computed(() => props.step === 'any' || Number(props.step ?? 1) % 1 !== 0)
  const negative = computed(() => props.min === undefined || Number(props.min) < 0)
  const language = () => typeof document === 'undefined' ? 'en' : document.documentElement.lang
  function message(error: string) {
    const labels: Record<string, [string,string,string]> = {
      required: ['ກະລຸນາໃສ່ຕົວເລກ','กรุณาใส่ตัวเลข','Enter a number.'],
      min: [`ຕ່ຳສຸດ ${Number(props.min)/scale.value}`,`ขั้นต่ำ ${Number(props.min)/scale.value}`,`Minimum ${Number(props.min)/scale.value}.`],
      max: [`ສູງສຸດ ${Number(props.max)/scale.value}`,`สูงสุด ${Number(props.max)/scale.value}`,`Maximum ${Number(props.max)/scale.value}.`],
      step: ['ກວດສອບຈຳນວນ/ທົດສະນິຍົມ','ตรวจสอบจำนวนหรือทศนิยม','Check the amount or decimal precision.']
    }
    return error ? labels[error]?.[language().startsWith('lo')?0:language().startsWith('th')?1:2] || '' : ''
  }
  function validate() {
    invalid.value = message(numericConstraint(display.value.replace(/,/g,''), props.min === undefined ? undefined : Number(props.min)/scale.value, props.max === undefined ? undefined : Number(props.max)/scale.value, props.step ?? 1, !!props.required))
    input.value?.setCustomValidity(invalid.value)
  }
  watch(() => props.modelValue, value => {
    const current = numericStorageValue(numericModel(display.value.replace(/,/g,'')),scale.value)
    if (!focused.value || String(current) !== String(value ?? '')) display.value = formatted()
    validate()
  })
  watch(() => [props.min,props.max,props.required],validate)
  watch(() => [props.step,props.scale],()=>{display.value=formatted();validate()})
  function focus(event: FocusEvent) {
    if(event.target instanceof HTMLInputElement) input.value = event.target
    focused.value = true
  }
  function change(event: Event) {
    const el = event.target
    if (!(el instanceof HTMLInputElement)) return
    input.value = el
    if ((event as InputEvent).isComposing) return
    const digits = el.value.slice(0, el.selectionStart ?? el.value.length).replace(/,/g,'').length
    let typed=el.value
    // iOS decimal keyboard may return a locale comma; explicit typing in a
    // decimal field means decimal, while pasted commas must be valid grouping.
    if (decimal.value && (event as InputEvent).data === ',' && (event as InputEvent).inputType === 'insertText' && !typed.includes('.')) {
      const at=(el.selectionStart ?? typed.length)-1
      typed=typed.slice(0,at)+'.'+typed.slice(at+1)
    }
    const raw = readNumericDraft(typed, decimal.value, (event as InputEvent).inputType === 'insertFromPaste', negative.value)
    if (raw === null) {
      el.value = display.value
      el.setSelectionRange(numericCaret(display.value,digits),numericCaret(display.value,digits))
      return
    }
    const next = groupedDraft(raw)
    display.value = next
    el.value = next
    const caret = numericCaret(next,digits)
    el.setSelectionRange(caret,caret)
    const number = numericStorageValue(numericModel(raw),scale.value)
    update(props.asString && number !== '' ? String(number) : number)
    validate()
  }
  function blur(event: FocusEvent) {
    focused.value = false
    if(event.target instanceof HTMLInputElement) input.value = event.target
    display.value = formatted()
    if(input.value) input.value.value = display.value
    validate()
  }
  return {display,decimal,invalid,focus,change,blur}
}
