// These six buckets are mutually exclusive. Transit and pickup are subgroups
// of the three overdue age buckets, so never add them again to the bell count.
export type FollowupCounts={days3:number;days5:number;days7:number;returning:number;awaitingBranch:number;needsReview:number;transitOverdue?:number;pickupOverdue?:number}
export function carrierFollowupTotal(f:FollowupCounts|undefined):number {
 return f?f.days3+f.days5+f.days7+f.returning+f.awaitingBranch+f.needsReview:0
}
export function validCarrierFollowupCounts(f:FollowupCounts):boolean {
 if(![f.days3,f.days5,f.days7,f.returning,f.awaitingBranch,f.needsReview].every(n=>Number.isSafeInteger(n)&&n>=0))return false
 if(f.transitOverdue==null&&f.pickupOverdue==null)return true // older server
 return typeof f.transitOverdue==='number'&&typeof f.pickupOverdue==='number'&&[f.transitOverdue,f.pickupOverdue].every(n=>Number.isSafeInteger(n)&&n>=0)&&f.transitOverdue+f.pickupOverdue===f.days3+f.days5+f.days7
}
