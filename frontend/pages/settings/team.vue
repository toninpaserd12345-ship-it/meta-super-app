<script setup lang="ts">
import { assignableRoles, canManageMember, roleRank, teamRoles } from '~/utils/team-roles'
import type { AccountRole, Permission } from '~/types/auth'
definePageMeta({ middleware: 'auth' })
type TeamMember = { role: AccountRole; claims: Permission[]; user: { id: string; name: string; email: string } }
const fetchApi = (url: string, options?: any) => $fetch(url, { ...options, headers: { 'X-Packdee-Workspace': activeAccount.value?.id || '' }, retry: 0 })
const { user, can, activeAccount } = useAuth()
if(!can('users:read'))throw createError({statusCode:403})
const mayManageWarehouse = computed(() => ['owner', 'admin'].some(role => role === user.value?.accounts?.find(member => member.account.id === activeAccount.value?.id)?.role) && can('users:update'))
const { l } = useLocale()
const actorRole = computed(() => user.value?.accounts?.find(m => m.account.id === activeAccount.value?.id)?.role)
const choices = computed(() => assignableRoles(actorRole.value))
const canInvite = computed(() => activeAccount.value?.id === currentWorkspace && can('users:invite') && choices.value.length > 0)
const canChange = (m: TeamMember) => !loadError.value && activeAccount.value?.id === currentWorkspace && can('users:update') && canManageMember(actorRole.value, user.value?.id, m)
const canRemove = (m: TeamMember) => !loadError.value && activeAccount.value?.id === currentWorkspace && can('users:remove') && canManageMember(actorRole.value, user.value?.id, m)
const roleNames: Record<AccountRole, {lo:string;th:string;en:string}> = {
  owner:{lo:'ເຈົ້າຂອງ',th:'เจ้าของ',en:'Owner'},
  admin:{lo:'ຜູ້ບໍລິຫານ',th:'ผู้ดูแล',en:'Admin'},
  manager:{lo:'ຜູ້ຈັດການ',th:'ผู้จัดการ',en:'Manager'},
  sales:{lo:'ພະນັກງານຂາຍ / Chat',th:'พนักงานขาย / Chat',en:'Chat sales agent'},
  member:{lo:'ພະນັກງານ / Cashier',th:'พนักงาน / Cashier',en:'Employee / Cashier'},
  viewer:{lo:'ຜູ້ເບິ່ງ',th:'ผู้ดูข้อมูล',en:'Viewer'}
}
const roleHelp: Record<AccountRole, {lo:string;th:string;en:string}> = {
  owner:{lo:'ສິດເຕັມຂອງ Workspace',th:'สิทธิ์เต็มในเวิร์กสเปซ',en:'Full workspace access'},
  admin:{lo:'ຈັດການທີມ, ຂາຍ, ລາຍງານ ແລະຕັ້ງຄ່າ',th:'จัดการทีม การขาย รายงานและการตั้งค่า',en:'Manage team, sales, reports and settings'},
  manager:{lo:'ຈັດການເພຈ, ລູກຄ້າ, ອໍເດີ ແລະລາຍງານ',th:'จัดการเพจ ลูกค้า ออเดอร์และรายงาน',en:'Manage pages, customers, orders and reports'},
  sales:{lo:'ຕອບ Chat/Comment, ເບິ່ງລູກຄ້າ ແລະສ້າງອໍເດີ; ບໍ່ຈັດການ Page, Ads ຫຼືການເງິນ',th:'ตอบแชท/คอมเมนต์ ดูลูกค้าและสร้างออเดอร์ ไม่จัดการเพจ โฆษณาหรือการเงิน',en:'Reply to chat/comments, view customers and create orders; no Page setup, ads or finance administration'},
  member:{lo:'ເບິ່ງລູກຄ້າ, ສ້າງ ແລະແກ້ອໍເດີ',th:'ดูลูกค้า สร้างและแก้ไขออเดอร์',en:'View customers, create and update orders'},
  viewer:{lo:'ເບິ່ງຂໍ້ມູນ ແລະລາຍງານ',th:'ดูข้อมูลและรายงาน',en:'View data and reports'}
}
const roleName=(role:AccountRole)=>roleNames[role] ? l(roleNames[role]) : role
const roleDescription=(role:AccountRole)=>roleHelp[role] ? l(roleHelp[role]) : ''
const currentWorkspace = activeAccount.value?.id
let loadEpoch=0
const search = ref('')
const editTarget = ref<TeamMember|null>(null)
const editRole = ref<AccountRole>('member')
const actionError = ref('')
const changed = ref('')
const sortedMembers = computed(()=>[...members.value].filter(m=>[m.user.name,m.user.email,roleName(m.role)].some(v=>v?.toLowerCase().includes(search.value.trim().toLowerCase()))).sort((a,b)=>roleRank(b.role)-roleRank(a.role)))
const isMine = (m:TeamMember) => String(m.user.id) === String(user.value?.id)
const roleEditValid = computed(()=>!!editTarget.value && canChange(editTarget.value) && choices.value.includes(editRole.value) && editRole.value !== editTarget.value.role && !updatingMember.value && activeAccount.value?.id === currentWorkspace)
function openEdit(member:TeamMember) {
  if(!canChange(member) || updatingMember.value) return
  editTarget.value=member; editRole.value=member.role; actionError.value=''; changed.value=''
}
function openInvite(){
  if(!canInvite.value || updatingMember.value) return
  inviteForm.value.role=choices.value.includes('member')?'member':choices.value[choices.value.length-1]!
  inviteError.value=''; inviteModal.value=true
}

const members = ref<TeamMember[]>([])
const loading = ref(true)
const loadError = ref('')
const updatingMember = ref('')

const inviteModal = ref(false)
const inviteForm = ref({ email: '', name: '', role: 'member' as AccountRole })
const inviteError = ref('')
const inviteLoading = ref(false)
const inviteResult = ref<any>(null)

const loadMembers = async () => {
  if(!can('users:read') || !activeAccount.value?.id || activeAccount.value.id!==currentWorkspace) { members.value=[]; loading.value=false; return }
  const epoch=++loadEpoch
  const workspace=activeAccount.value.id
  loading.value = true
  loadError.value = ''
  try {
    const result = await fetchApi('/api/proxy/api/v1/team') as TeamMember[]
    if(epoch===loadEpoch && workspace===activeAccount.value?.id) members.value = (result || []).filter(m => !!m.user)
  } catch (err: any) {
    if(epoch===loadEpoch && workspace===activeAccount.value?.id) loadError.value = err?.data?.message || err?.statusMessage || l({lo:'ບໍ່ສາມາດໂຫຼດສະມາຊິກທີມໄດ້',th:'ไม่สามารถโหลดสมาชิกทีมได้',en:'Team members could not be loaded.'})
  } finally {
    if(epoch===loadEpoch) loading.value = false
  }
}
const updateRole = async () => {
  const member=editTarget.value
  if (!member || !roleEditValid.value) return
  const workspace = activeAccount.value?.id
  updatingMember.value = member.user.id
  actionError.value=''
  try {
    await fetchApi(`/api/proxy/api/v1/team/${encodeURIComponent(member.user.id)}`, { method: 'PUT', body: { role:editRole.value } })
    if(workspace!==activeAccount.value?.id)return
    editTarget.value=null
    changed.value=l({lo:'ປ່ຽນ Role ສຳເລັດ',th:'เปลี่ยนบทบาทสำเร็จ',en:'Role updated.'})
    await loadMembers()
  } catch (err: any) {
    if(workspace===activeAccount.value?.id)actionError.value = err?.data?.message || err?.statusMessage || l({lo:'ບໍ່ສາມາດປ່ຽນ Role ໄດ້',th:'ไม่สามารถเปลี่ยนบทบาทได้',en:'The member role could not be updated.'})
  } finally {
    if(workspace===activeAccount.value?.id)updatingMember.value = ''
  }
}
const submitInvite = async () => {
  if(inviteLoading.value || !canInvite.value || !choices.value.includes(inviteForm.value.role) || !inviteForm.value.name.trim() || !inviteForm.value.email.trim() || activeAccount.value?.id!==currentWorkspace)return
  const workspace=activeAccount.value?.id
  inviteLoading.value = true
  inviteError.value = ''
  try {
    const res = await fetchApi('/api/proxy/api/v1/team/invite', {
      method: 'POST',
      body: { ...inviteForm.value, name: inviteForm.value.name.trim(), email: inviteForm.value.email.trim() }
    })
    if(workspace!==activeAccount.value?.id)return
    inviteResult.value = res
    await loadMembers()
  } catch (err: any) {
    if(workspace===activeAccount.value?.id)inviteError.value = err?.data?.message || err?.statusMessage || l({lo:'ເຊີນສະມາຊິກບໍ່ສຳເລັດ',th:'เชิญสมาชิกไม่สำเร็จ',en:'Failed to invite user'})
  } finally {
    if(workspace===activeAccount.value?.id)inviteLoading.value = false
  }
}

const closeInviteModal = () => {
  if(inviteLoading.value)return
  inviteModal.value = false
  inviteResult.value = null
  inviteForm.value = { email: '', name: '', role: 'member' }
}

const removeMember = async (member: TeamMember) => {
  if (!canRemove(member) || updatingMember.value || activeAccount.value?.id!==currentWorkspace) return
  if (!confirm(l({lo:'ຢືນຢັນເອົາສະມາຊິກອອກ: ',th:'ยืนยันนำสมาชิกออก: ',en:'Remove member: '}) + member.user.name + '?')) return
  const workspace=activeAccount.value?.id
  updatingMember.value=member.user.id
  actionError.value=''
  try {
    await fetchApi(`/api/proxy/api/v1/team/${encodeURIComponent(member.user.id)}`, { method: 'DELETE' })
    if(workspace===activeAccount.value?.id)await loadMembers()
  } catch (err: any) {
    if(workspace===activeAccount.value?.id)actionError.value=err?.data?.message || err?.statusMessage || l({lo:'ເອົາສະມາຊິກອອກບໍ່ສຳເລັດ',th:'นำสมาชิกออกไม่สำเร็จ',en:'Failed to remove member'})
  } finally {
    if(workspace===activeAccount.value?.id)updatingMember.value=''
  }
}

watch(()=>activeAccount.value?.id,()=>{loadEpoch++;members.value=[];editTarget.value=null;inviteModal.value=false;inviteResult.value=null;loading.value=false},{flush:'sync'})
onMounted(loadMembers)
</script>

<template>
  <div class="settings-section">
    <div class="header-row">
      <div>
        <h2>{{ l({lo:'ສະມາຊິກທີມ',th:'สมาชิกทีม',en:'Team Members'}) }}</h2>
        <p class="subtitle">{{ l({lo:'ຈັດການຜູ້ທີ່ເຂົ້າໃຊ້ Workspace ໄດ້',th:'จัดการผู้ที่สามารถเข้าถึงพื้นที่ทำงาน',en:'Manage who has access to your workspace.'}) }}</p>
      </div>
      <button v-if="canInvite" class="btn-primary" :disabled="!!updatingMember" @click="openInvite">
        <v-icon icon="mdi-account-plus-outline" /> {{ l({lo:'ເຊີນສະມາຊິກ',th:'เชิญสมาชิก',en:'Invite Member'}) }}
      </button>
    </div>
    
    <p v-if="!can('users:read')" class="empty-state" role="status">{{ l({lo:'Role ຂອງທ່ານບໍ່ສາມາດເບິ່ງທີມໄດ້',th:'บทบาทของคุณไม่มีสิทธิ์ดูทีม',en:'Your role cannot view the team.'}) }}</p>
    <template v-else>
      <NuxtLink v-if="mayManageWarehouse" class="warehouse-link" to="/settings/warehouse-access">
        <v-icon icon="mdi-warehouse" size="22"/><span>{{ l({lo:'ສິດເຂົ້າເຖິງສາງ',th:'สิทธิ์เข้าถึงคลัง',en:'Warehouse access'}) }}</span><v-icon icon="mdi-chevron-right" size="18"/>
      </NuxtLink>
      <details class="role-guide">
        <summary>{{ l({lo:'Role ແຕ່ລະປະເພດເຮັດຫຍັງໄດ້?',th:'แต่ละบทบาททำอะไรได้บ้าง?',en:'What can each role do?'}) }}</summary>
        <p class="subtitle">{{ l({lo:'ສິດເລີ່ມຕົ້ນ; ການຈຳກັດສາງຍັງມີຜົນ.',th:'สิทธิ์เริ่มต้น; ข้อจำกัดคลังยังมีผล',en:'Default permissions; warehouse restrictions still apply.'}) }}</p>
        <dl><div v-for="role in teamRoles" :key="role"><dt>{{ roleName(role) }}</dt><dd>{{ roleDescription(role) }}</dd></div></dl>
      </details>
      <label class="search-row">
        <v-icon icon="mdi-magnify" size="20"/>
        <input v-model="search" :placeholder="l({lo:'ຄົ້ນຫາຊື່, Email',th:'ค้นหาชื่อ อีเมล',en:'Search name, email'})" :aria-label="l({lo:'ຄົ້ນຫາສະມາຊິກ',th:'ค้นหาสมาชิก',en:'Search members'})"/>
      </label>
      <p v-if="changed" role="status" class="success-note">{{ changed }}</p>
      <p v-if="actionError && !editTarget" role="alert" class="error-msg">{{actionError}}</p>
      <div v-if="loading" class="loading" role="status">{{ l({lo:'ກຳລັງໂຫຼດສະມາຊິກ...',th:'กำลังโหลดสมาชิก...',en:'Loading members...'}) }}</div>
      <v-alert v-if="loadError" type="error" variant="tonal" class="mb-4">
        {{ loadError }} <button class="inline-action" @click="loadMembers">{{ l({lo:'ລອງໃໝ່',th:'ลองอีกครั้ง',en:'Retry'}) }}</button>
      </v-alert>
      <div v-if="!loading" class="member-list">
        <p class="list-count">{{ sortedMembers.length }} / {{ members.length }} {{ l({lo:'ສະມາຊິກ',th:'สมาชิก',en:'members'}) }}</p>
        <article v-for="member in sortedMembers" :key="member.user.id" class="member-row">
          <div class="member-avatar">{{ (member.user.name || member.user.email || '?').charAt(0).toUpperCase() }}</div>
          <div class="member-identity">
            <strong>{{ member.user.name }} <small v-if="isMine(member)">· {{ l({lo:'ທ່ານ',th:'คุณ',en:'You'}) }}</small></strong>
            <span>{{ member.user.email }}</span>
            <span class="role-tag">{{ roleName(member.role) }}</span>
          </div>
          <div class="member-actions" v-if="canChange(member) || canRemove(member)">
            <button v-if="canChange(member)" class="btn-secondary" :disabled="!!updatingMember" @click="openEdit(member)">{{ l({lo:'ປ່ຽນ Role',th:'เปลี่ยนบทบาท',en:'Change role'}) }}</button>
            <button v-if="canRemove(member)" class="remove-button" :disabled="!!updatingMember" @click="removeMember(member)" :aria-label="l({lo:'ເອົາສະມາຊິກອອກ',th:'นำสมาชิกออก',en:'Remove member'})" :title="l({lo:'ເອົາສະມາຊິກອອກ',th:'นำสมาชิกออก',en:'Remove member'})"><v-icon icon="mdi-delete-outline" size="20"/></button>
          </div>
        </article>
        <p v-if="!sortedMembers.length && !loadError" class="empty-state">{{ l({lo:'ບໍ່ພົບສະມາຊິກ',th:'ไม่พบสมาชิก',en:'No members found'}) }}</p>
      </div>
    </template>

    <v-dialog :model-value="!!editTarget" :persistent="!!updatingMember" aria-labelledby="team-role-title" max-width="440" @update:model-value="v=>{if(!v&&!updatingMember)editTarget=null}">
      <v-card v-if="editTarget" class="role-dialog pa-5">
        <h3 id="team-role-title">{{ l({lo:'ປ່ຽນ Role',th:'เปลี่ยนบทบาท',en:'Change role'}) }}</h3>
        <p class="subtitle">{{ editTarget.user.name }} · {{ roleName(editTarget.role) }}</p>
        <form @submit.prevent="updateRole" class="invite-form">
          <label class="form-group">{{ l({lo:'Role ໃໝ່',th:'บทบาทใหม่',en:'New role'}) }}
            <select v-model="editRole" :disabled="!!updatingMember"><option v-for="role in choices" :key="role" :value="role">{{ roleName(role) }}</option></select>
          </label>
          <p class="role-explanation">{{ roleDescription(editRole) }}</p>
          <p class="subtitle">{{ l({lo:'ເມື່ອຢືນຢັນ ສິດຈະປ່ຽນເປັນຄ່າເລີ່ມຕົ້ນຂອງ Role ໃໝ່.',th:'เมื่อยืนยัน สิทธิ์จะเปลี่ยนเป็นค่าเริ่มต้นของบทบาทใหม่',en:'Confirmation resets permissions to the new role defaults.'}) }}</p>
          <p v-if="actionError" role="alert" class="error-msg">{{ actionError }}</p>
          <div class="modal-actions"><button type="button" class="btn-secondary" :disabled="!!updatingMember" @click="editTarget=null">{{ l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'}) }}</button><button type="submit" class="btn-primary" :disabled="!roleEditValid">{{ l({lo:'ຢືນຢັນ',th:'ยืนยัน',en:'Confirm'}) }}</button></div>
        </form>
      </v-card>
    </v-dialog>

    <!-- Invite Modal -->
    <v-dialog :model-value="inviteModal" :persistent="inviteLoading" aria-labelledby="team-invite-title" max-width="440" @update:model-value="v=>{if(!v)closeInviteModal()}">
      <v-card class="modal-content">
        <h3 id="team-invite-title">{{ l({lo:'ເຊີນສະມາຊິກທີມ',th:'เชิญสมาชิกทีม',en:'Invite Team Member'}) }}</h3>
        
        <div v-if="inviteResult" class="success-box">
          <v-icon icon="mdi-check-circle" color="green" />
          <p>{{ l({lo:'ເຊີນຜູ້ໃຊ້ສຳເລັດ!',th:'เชิญผู้ใช้สำเร็จ!',en:'User successfully invited!'}) }}</p>
          <div v-if="inviteResult.password" class="password-box">
            <small>{{ l({lo:'ລະຫັດຊົ່ວຄາວຂອງ User ໃໝ່. ສົ່ງໃຫ້ສະເພາະຜູ້ນີ້.',th:'รหัสชั่วคราวของผู้ใช้ใหม่ ส่งให้เฉพาะผู้ใช้นี้',en:'New user temporary password. Share only with this user.'}) }}</small>
            <strong>{{ inviteResult.password }}</strong>
          </div>
          <button class="btn-primary full-width" @click="closeInviteModal" style="margin-top: 16px;">{{ l({lo:'ສຳເລັດ',th:'เสร็จ',en:'Done'}) }}</button>
        </div>

        <form v-else @submit.prevent="submitInvite" class="invite-form">
          <div v-if="inviteError" class="error-msg">
            <v-icon icon="mdi-alert-circle-outline" size="18" class="mr-1" />
            <span>{{ inviteError }}</span>
          </div>
          
          <div class="form-group">
            <label for="invite-name">{{ l({lo:'ຊື່',th:'ชื่อ',en:'Name'}) }}</label>
            <input 
              id="invite-name" 
              type="text" 
              v-model="inviteForm.name" 
              required 
              placeholder="Full name" 
              :class="{ 'input-error': !!inviteError }"
              :aria-invalid="!!inviteError"
            />
          </div>
          
          <div class="form-group">
            <label for="invite-email">{{ l({lo:'ອີເມວ',th:'อีเมล',en:'Email Address'}) }}</label>
            <input 
              id="invite-email" 
              type="email" 
              v-model="inviteForm.email" 
              required 
              placeholder="Email address" 
              :class="{ 'input-error': !!inviteError }"
              :aria-invalid="!!inviteError"
            />
          </div>
          
          <div class="form-group">
            <label for="invite-role">{{ l({lo:'ບົດບາດ',th:'บทบาท',en:'Role'}) }}</label>
            <select 
              id="invite-role" 
              v-model="inviteForm.role"
              :class="{ 'input-error': !!inviteError }"
              :aria-invalid="!!inviteError"
            >
              <option v-for="role in choices" :key="role" :value="role">{{ roleName(role) }}</option>
            </select>
            <p class="role-explanation">{{ roleDescription(inviteForm.role) }}</p>
          </div>
          
          <div class="modal-actions">
            <button type="button" class="btn-secondary" @click="closeInviteModal">{{ l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'}) }}</button>
            <button type="submit" class="btn-primary" :disabled="inviteLoading || !canInvite || !choices.includes(inviteForm.role) || !inviteForm.name.trim() || !inviteForm.email.trim()">
              {{ inviteLoading ? l({lo:'ກຳລັງເຊີນ...',th:'กำลังเชิญ...',en:'Inviting...'}) : l({lo:'ສົ່ງຄຳເຊີນ',th:'ส่งคำเชิญ',en:'Send Invite'}) }}
            </button>
          </div>
        </form>
      </v-card>
    </v-dialog>
  </div>
</template>

<style scoped>
.settings-section{min-width:0}
.settings-section h2{font-size:20px;line-height:1.4;margin:0 0 4px;font-weight:700}
.subtitle,.list-count{font-size:13px;color:var(--color-text-secondary);margin:0}
.header-row{display:flex;align-items:flex-start;justify-content:space-between;gap:12px;flex-wrap:wrap;margin-bottom:16px}
.header-row .btn-primary{display:inline-flex;gap:6px;align-items:center}
.warehouse-link{display:flex;align-items:center;gap:10px;min-height:48px;color:var(--color-primary);text-decoration:none;border-block:1px solid var(--color-border-subtle);margin-bottom:12px}
.warehouse-link span{flex:1}
.role-guide{border-bottom:1px solid var(--color-border-subtle);margin-bottom:14px}
.role-guide summary{min-height:44px;padding:12px 0;font-weight:600;font-size:14px;cursor:pointer;color:var(--color-primary)}
.role-guide dl{margin:10px 0}
.role-guide dl div{padding:8px 0;display:grid;gap:2px;border-top:1px solid var(--color-border-subtle)}
.role-guide dt{font-size:13px;font-weight:650}
.role-guide dd{font-size:13px;color:var(--color-text-secondary)}
.search-row{display:flex;gap:8px;align-items:center;border:1px solid var(--color-border);border-radius:9px;padding:0 12px;min-height:48px;margin-bottom:12px}
.search-row input{min-width:0;flex:1;height:46px;outline:none;color:var(--color-text)}
.search-row:focus-within{outline:2px solid var(--color-primary)}
.member-row{display:flex;align-items:center;gap:12px;padding:14px 0;border-bottom:1px solid var(--color-border-subtle);min-width:0;flex-wrap:wrap}
.member-avatar{display:grid;place-items:center;width:40px;height:40px;border-radius:50%;background:var(--color-primary-soft);color:var(--color-primary);font-weight:700;flex:none}
.member-identity{display:grid;gap:2px;flex:1;min-width:0;overflow-wrap:anywhere}
.member-identity strong{font-size:14px;color:var(--color-text)}
.member-identity span,.member-identity small{font-size:12px;color:var(--color-text-secondary)}
.member-identity .role-tag{justify-self:start;background:var(--color-primary-softer);color:var(--color-primary);border-radius:6px;padding:3px 8px;margin-top:4px}
.member-actions{display:flex;align-items:center;gap:8px}
.remove-button{display:grid;place-items:center;width:44px;height:44px;color:var(--color-error);border:1px solid var(--color-border);border-radius:8px}
.btn-primary,.btn-secondary{min-height:44px}
.inline-action{color:var(--color-primary);padding:6px;min-height:44px}
.empty-state,.loading{padding:16px 0;color:var(--color-text-secondary)}
.success-note{font-size:13px;color:var(--color-success);margin:10px 0}
.error-msg{font-size:13px;color:var(--color-error);overflow-wrap:anywhere}
.modal-content{background:var(--color-surface);width:100%;max-width:440px;max-height:calc(100dvh - 32px);overflow:auto;border-radius:16px;padding:20px;box-shadow:0 10px 30px rgba(0,0,0,.14)}
.modal-content h3,.role-dialog h3{font-size:18px;margin-bottom:12px}
.invite-form{display:flex;flex-direction:column;gap:14px}
.form-group{display:flex;flex-direction:column;gap:6px;font-size:13px;font-weight:600}
.form-group input,.form-group select{padding:10px 12px;min-height:48px;border:1px solid var(--color-border);border-radius:8px;background:var(--color-surface);color:var(--color-text);width:100%;font-weight:400}
.modal-actions{display:flex;justify-content:flex-end;gap:10px}
.role-explanation{color:var(--color-text-secondary);font-size:13px;font-weight:400;margin:0}
.success-box{text-align:center;padding:16px 0}
.password-box{margin-top:16px;padding:12px;background:var(--color-background);border-radius:8px;border:1px dashed var(--color-primary)}
.password-box strong{display:block;font-size:20px;font-family:monospace;margin-top:8px;overflow-wrap:anywhere}
@media(max-width:480px){.header-row .btn-primary{width:100%;justify-content:center}.member-actions{width:100%;padding-left:52px}.member-actions .btn-secondary{flex:1}.modal-actions>*{flex:1}.search-row input{font-size:16px}}
</style>
