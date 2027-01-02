type Localized = Record<'lo' | 'th' | 'en', string>
type APIError = { status?: number; statusCode?: number; response?: { status?: number }; data?: { code?: unknown } }

// The gateway returns sanitized codes. Never show an upstream response body.
export function describeAnousithError(value: unknown): { status: number; diagnostic: string; text: Localized } {
  const e = value as APIError | null
  const status = Number(e?.statusCode || e?.response?.status || e?.status || 0)
  const safeCode = typeof e?.data?.code === 'string' && /^(?:packdee_[a-z_]{1,30}|login_[a-z_]{1,30}|carrier_limit|carrier_direction_unverified|reconnect|conflict|unverified|inbox_(?:requested|accepted|session|cooldown_read|cooldown_write|cache_read|cache_encode|cache_write|cache_decode|link_lookup)_(?:validation|transport|http|graphql|decode|timeout))$/.test(e.data.code) ? e.data.code : ''
  const text: Localized =
    safeCode==='carrier_direction_unverified' ? {lo:'ຂົນສົ່ງຍັງບໍ່ຢືນຢັນວ່າສົ່ງລູກຄ້າຫຼືຕີກັບ. ຮັກສາສະຖານະເດີມ.',th:'ขนส่งยังไม่ยืนยันว่าเป็นการส่งลูกค้าหรือตีกลับ คงสถานะเดิมไว้',en:'Carrier completion direction is unverified. Existing order status is preserved.'} :
    status === 401 ? { lo:'ກະລຸນາ Login Packdee ໃໝ່.', th:'กรุณาเข้าสู่ระบบ Packdee ใหม่', en:'Sign in to Packdee again.' } :
    status === 403 ? { lo:'ບໍ່ມີສິດໃນ Workspace ນີ້.', th:'ไม่มีสิทธิ์ใน Workspace นี้', en:'Workspace access denied.' } :
    status === 422 ? { lo:'ກວດສະຖານະ Anousith ໃນ Settings.', th:'ตรวจสอบการเชื่อมต่อ Anousith ในการตั้งค่า', en:'Check Anousith connection in Settings.' } :
    status === 429 ? { lo:'Anousith ຈຳກັດ Request. ກະລຸນາລໍຖ້າ.', th:'Anousith จำกัดคำขอ กรุณารอ', en:'Anousith requests are limited. Please wait.' } :
    status === 424 ? { lo:"ການ Sync ຖືກຂັດຂ້ອງ. ຂໍ້ມູນເກົ່າຍັງຖືກຮັກສາ.", th:"ซิงค์ไม่สำเร็จ ข้อมูลชุดเดิมยังคงอยู่", en:"Sync failed. Last complete snapshot is preserved." } :
    status === 504 ? { lo:'ໝົດເວລາລໍຖ້າ. ກວດການເຊື່ອມຕໍ່.', th:'หมดเวลารอ ตรวจสอบการเชื่อมต่อ', en:'Request timed out. Check the connection.' } :
    { lo:'ໂຫຼດຂໍ້ມູນ Anousith ບໍ່ສຳເລັດ. ລອງກວດສະຖານະອີກຄັ້ງ.', th:'โหลดข้อมูล Anousith ไม่สำเร็จ ตรวจสอบอีกครั้ง', en:'Unable to load Anousith data. Check the connection.' }
  return { status, text, diagnostic: [status ? 'HTTP ' + status : 'NETWORK', safeCode].filter(Boolean).join(' · ') }
}
