// Safe public codes, with no carrier/customer identifiers or payment data.
const labels:Record<string,string>={
 pending:'ລໍຢືນຢັນ',confirmed:'ຢືນຢັນແລ້ວ',packing:'ກຳລັງແພັກ',packed:'ແພັກສິນຄ້າແລ້ວ',
 awaiting_branch_receipt:'ລໍສາຂາຂົນສົ່ງຮັບເຄື່ອງ',branch_received:'ສາຂາຂົນສົ່ງຮັບເຄື່ອງແລ້ວ',shipping:'ກຳລັງຈັດສົ່ງ',shipped:'ສົ່ງເຄື່ອງແລ້ວ',
 in_transit:'ພັດສະດຸກຳລັງຂົນສົ່ງ',arrived:'ພັດສະດຸຮອດສາຂາປາຍທາງແລ້ວ',delivered:'ສົ່ງສຳເລັດ',returning:'ພັດສະດຸກຳລັງຕີກັບ',returned:'ຕີກັບແລ້ວ',cancelled:'ຍົກເລີກ',carrier_review:'ລໍກວດສະຖານະຈາກຂົນສົ່ງ',
}
export function publicOrderStatusLabel(code:unknown):string{
 return typeof code==='string'&&Object.prototype.hasOwnProperty.call(labels,code)?(labels[code]??'ສະຖານະຍັງບໍ່ທັນຊັດເຈນ'):'ສະຖານະຍັງບໍ່ທັນຊັດເຈນ'
}
