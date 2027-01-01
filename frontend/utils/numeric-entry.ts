// Presentation only: the model is an ungrouped number (or the original empty state).
export function normalizeNumericDigits(value: string): string {
  return value.replace(/[໐-໙๐-๙０-９]/g, c => {
    const n = c.charCodeAt(0)
    return String(n - (n >= 0xff10 ? 0xff10 : n >= 0x0ed0 ? 0x0ed0 : 0x0e50))
  })
}

export function groupedDraft(raw: string): string {
  const [integer = '', fraction] = raw.split('.')
  const grouped = integer.replace(/\B(?=(\d{3})+(?!\d))/g, ',')
  return fraction === undefined ? grouped : grouped + '.' + fraction
}

export function numericDraft(value: unknown, minimumFractionDigits = 0): string {
  if (value === '' || value == null) return ''
  const number = Number(value)
  if (!Number.isFinite(number)) return ''
  // No rounding, group separators or exponential notation in raw editing state.
  return groupedDraft(number.toLocaleString('en-US', { useGrouping: false, minimumFractionDigits, maximumFractionDigits: 20 }))
}

export function readNumericDraft(value: string, allowDecimal: boolean, pasted = false, allowNegative = false): string | null {
  const text = normalizeNumericDigits(value).trim()
  // A comma is a grouping separator, never a decimal separator. Ambiguous pasted
  // values are refused; a misplaced comma cannot turn 1,2 into 12.
  if (pasted && text.includes(',') && !/^-?\d{1,3}(,\d{3})+(\.\d*)?$/.test(text)) return null
  const raw = text.replace(/,/g, '')
  const pattern = allowDecimal ? /^-?\d*(\.\d*)?$/ : /^-?\d*$/
  if (!pattern.test(raw) || (!allowNegative && raw.startsWith('-'))) return null
  if (raw !== '' && raw !== '.' && raw !== '-' && raw !== '-.' &&
      (!Number.isFinite(Number(raw)) || Math.abs(Number(raw)) > Number.MAX_SAFE_INTEGER)) return null
  return raw
}

export function numericModel(raw: string): number | '' {
  if (!raw || raw === '.' || raw === '-' || raw === '-.') return ''
  return Number(raw)
}

export function numericCaret(display: string, digitsBefore: number): number {
  if (digitsBefore <= 0) return 0
  let count = 0
  for (let i = 0; i < display.length; i++) {
    if (display[i] !== ',' && ++count === digitsBefore) return i + 1
  }
  return display.length
}

export function numericConstraint(raw: string, min: unknown, max: unknown, step: unknown, required: boolean): string {
  const value = numericModel(raw)
  if (value === '') return required ? 'required' : ''
  if (min !== undefined && min !== '' && value < Number(min)) return 'min'
  if (max !== undefined && max !== '' && value > Number(max)) return 'max'
  if (step !== 'any' && Number(step) > 0) {
    const units = (value - Number(min || 0)) / Number(step)
    if (Math.abs(units - Math.round(units)) > Math.max(1e-8, Math.abs(units)*Number.EPSILON*4)) return 'step'
  }
  return ''
}

// Finance APIs that use integer minor units (e.g. 125050 satang) keep their
// contract; the merchant enters 1,250.50 THB. LAK has no minor-unit conversion.
export function numericDisplayValue(value: unknown, scale: number): unknown {
  if (value === '' || value == null) return value
  return Number(value) / scale
}
export function numericStorageValue(value: number | '', scale: number): number | '' {
  if (value === '' || scale === 1) return value
  const scaled = value * scale
  const rounded = Math.round(scaled)
  return Math.abs(scaled - rounded) < 1e-7 ? rounded : scaled
}
