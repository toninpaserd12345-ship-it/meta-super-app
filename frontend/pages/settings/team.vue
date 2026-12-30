<script setup lang="ts">
definePageMeta({ middleware: 'auth' })
const fetchApi = (url: string, options?: any) => $fetch(url, options)
const { user, can, activeAccount } = useAuth()
const mayManageWarehouse = computed(() => ['owner', 'admin'].some(role => role === user.value?.accounts?.find(member => member.account.id === activeAccount.value?.id)?.role) && can('users:update'))
const { l } = useLocale()

const members = ref<any[]>([])
const loading = ref(true)
const loadError = ref('')
const updatingMember = ref('')

const inviteModal = ref(false)
const inviteForm = ref({ email: '', name: '', role: 'member' })
const inviteError = ref('')
const inviteLoading = ref(false)
const inviteResult = ref<any>(null)

const loadMembers = async () => {
  loading.value = true
  loadError.value = ''
  try {
    members.value = await fetchApi('/api/proxy/api/v1/team') as any[]
  } catch (err: any) {
    loadError.value = err?.data?.message || err?.statusMessage || err?.message || l({lo:'ບໍ່ສາມາດໂຫຼດສະມາຊິກທີມໄດ້',th:'ไม่สามารถโหลดสมาชิกทีมได้',en:'Team members could not be loaded.'})
  } finally {
    loading.value = false
  }
}

const updateRole = async (member: any, role: string) => {
  if (!role || role === member.role) return
  const previous = member.role
  member.role = role
  updatingMember.value = member.user.id
  try {
    await fetchApi(`/api/proxy/api/v1/team/${member.user.id}`, { method: 'PUT', body: { role } })
  } catch (err: any) {
    member.role = previous
    loadError.value = err?.data?.message || err?.statusMessage || err?.message || l({lo:'ບໍ່ສາມາດອັບເດດບົດບາດໄດ້',th:'ไม่สามารถอัปเดตบทบาทสมาชิกได้',en:'The member role could not be updated.'})
  } finally {
    updatingMember.value = ''
  }
}

const submitInvite = async () => {
  inviteLoading.value = true
  inviteError.value = ''
  try {
    const res = await fetchApi('/api/proxy/api/v1/team/invite', {
      method: 'POST',
      body: inviteForm.value
    })
    inviteResult.value = res
    await loadMembers()
  } catch (err: any) {
    inviteError.value = err.message || 'Failed to invite user'
  } finally {
    inviteLoading.value = false
  }
}

const closeInviteModal = () => {
  inviteModal.value = false
  inviteResult.value = null
  inviteForm.value = { email: '', name: '', role: 'member' }
}

const removeMember = async (id: string) => {
  if (id === user.value?.id) {
    alert(l({lo:'ທ່ານບໍ່ສາມາດລຶບຕົນເອງອອກຈາກ Workspace ໄດ້',th:'คุณไม่สามารถลบตัวเองออกจากเวิร์กสเปซได้',en:'You cannot remove yourself from the workspace.'}))
    return
  }
  const target = members.value.find(m => m.user?.id === id)
  if (target?.role === 'owner') {
    alert(l({lo:'ບໍ່ສາມາດລຶບ Owner ໄດ້',th:'ไม่สามารถลบเจ้าของ (Owner) ได้',en:'Cannot remove the workspace owner.'}))
    return
  }
  if (!confirm(l({lo:'ຢືນຢັນການລຶບສະມາຊິກນີ້?',th:'ยืนยันการลบสมาชิกคนนี้?',en:'Are you sure you want to remove this member?'}))) return
  try {
    await fetchApi(`/api/proxy/api/v1/team/${id}`, { method: 'DELETE' })
    await loadMembers()
  } catch (err: any) {
    alert(err?.data?.message || err.message || 'Failed to remove member')
  }
}

onMounted(() => {
  loadMembers()
})
</script>

<template>
  <div class="settings-section">
    <div class="header-row">
      <div>
        <v-btn v-if="mayManageWarehouse" to="/settings/warehouse-access" variant="text" prepend-icon="mdi-warehouse">{{ l({lo:'ສິດເຂົ້າເຖິງສາງ',th:'สิทธิ์เข้าถึงคลัง',en:'Warehouse access'}) }}</v-btn>
        <h2>{{ l({lo:'ສະມາຊິກທີມ',th:'สมาชิกทีม',en:'Team Members'}) }}</h2>
        <p class="subtitle">{{ l({lo:'ຈັດການຜູ້ທີ່ເຂົ້າໃຊ້ Workspace ໄດ້',th:'จัดการผู้ที่สามารถเข้าถึงพื้นที่ทำงาน',en:'Manage who has access to your workspace.'}) }}</p>
      </div>
      <button class="btn-primary" :disabled="!can('users:invite')" @click="inviteModal = true">
        <v-icon icon="mdi-account-plus-outline" /> {{ l({lo:'ເຊີນສະມາຊິກ',th:'เชิญสมาชิก',en:'Invite Member'}) }}
      </button>
    </div>
    
    <div v-if="loading" class="loading">{{ l({lo:'ກຳລັງໂຫຼດສະມາຊິກ...',th:'กำลังโหลดสมาชิก...',en:'Loading members...'}) }}</div>
    <v-alert v-else-if="loadError" type="error" variant="tonal" closable class="mb-4" @click:close="loadError=''">
      {{ loadError }} <button class="inline-action" @click="loadMembers">{{ l({lo:'ລອງໃໝ່',th:'ลองอีกครั้ง',en:'Retry'}) }}</button>
    </v-alert>
    
    <div v-else class="members-table">
      <table>
        <thead>
          <tr>
            <th>{{ l({lo:'ຊື່',th:'ชื่อ',en:'Name'}) }}</th>
            <th>{{ l({lo:'ອີເມວ',th:'อีเมล',en:'Email'}) }}</th>
            <th>{{ l({lo:'ບົດບາດ',th:'บทบาท',en:'Role'}) }}</th>
            <th>{{ l({lo:'ການຈັດການ',th:'การจัดการ',en:'Actions'}) }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="member in members" :key="member.user.id">
            <td>{{ member.user.name }}</td>
            <td>{{ member.user.email }}</td>
            <td>
              <select 
                class="role-select" 
                :value="member.role" 
                :aria-label="l({ lo: 'ປ່ຽນບົດບາດ', th: 'เปลี่ยนบทบาท', en: 'Change Role' })"
                :disabled="!can('users:update') || updatingMember===member.user.id || member.role==='owner'" 
                @change="updateRole(member, ($event.target as HTMLSelectElement).value)"
              >
                <option v-if="member.role==='owner'" value="owner" disabled>{{ l({lo:'ເຈົ້າຂອງຮ້ານ (Owner)',th:'เจ้าของ (Owner)',en:'Owner'}) }}</option>
                <option value="admin">Admin</option>
                <option value="manager">Manager</option>
                <option value="member">Employee / Cashier</option>
                <option value="viewer">Viewer</option>
              </select>
            </td>
            <td>
              <button 
                class="btn-icon text-danger" 
                :disabled="!can('users:remove') || member.user.id === user?.id || member.role === 'owner'" 
                @click="removeMember(member.user.id)" 
                :title="member.role === 'owner' ? l({lo:'ບໍ່ສາມາດລຶບ Owner ໄດ້',th:'ไม่สามารถลบ Owner ได้',en:'Cannot remove owner'}) : member.user.id === user?.id ? l({lo:'ບໍ່ສາມາດລຶບຕົນເອງໄດ້',th:'ไม่สามารถลบตัวเองได้',en:'Cannot remove yourself'}) : l({lo:'ລຶບສະມາຊິກ',th:'ลบสมาชิก',en:'Remove member'})"
              >
                <v-icon icon="mdi-delete-outline" />
              </button>
            </td>
          </tr>
          <tr v-if="members.length === 0">
            <td colspan="4" class="empty-state">{{ l({lo:'ບໍ່ພົບສະມາຊິກ',th:'ไม่พบสมาชิก',en:'No members found'}) }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Invite Modal -->
    <div v-if="inviteModal" class="modal-overlay" @click.self="closeInviteModal">
      <div class="modal-content">
        <h3>{{ l({lo:'ເຊີນສະມາຊິກທີມ',th:'เชิญสมาชิกทีม',en:'Invite Team Member'}) }}</h3>
        
        <div v-if="inviteResult" class="success-box">
          <v-icon icon="mdi-check-circle" color="green" />
          <p>{{ l({lo:'ເຊີນຜູ້ໃຊ້ສຳເລັດ!',th:'เชิญผู้ใช้สำเร็จ!',en:'User successfully invited!'}) }}</p>
          <div v-if="inviteResult.password" class="password-box">
            <small>This user is new. Please share this temporary password with them:</small>
            <strong>{{ inviteResult.password }}</strong>
          </div>
          <button class="btn-primary full-width" @click="closeInviteModal" style="margin-top: 16px;">Done</button>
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
              <option value="admin">Admin</option>
              <option value="manager">Manager</option>
              <option value="member">Employee / Cashier</option>
                <option value="viewer">Viewer</option>
            </select>
          </div>
          
          <div class="modal-actions">
            <button type="button" class="btn-secondary" @click="closeInviteModal">{{ l({lo:'ຍົກເລີກ',th:'ยกเลิก',en:'Cancel'}) }}</button>
            <button type="submit" class="btn-primary" :disabled="inviteLoading">
              {{ inviteLoading ? l({lo:'ກຳລັງເຊີນ...',th:'กำลังเชิญ...',en:'Inviting...'}) : l({lo:'ສົ່ງຄຳເຊີນ',th:'ส่งคำเชิญ',en:'Send Invite'}) }}
            </button>
          </div>
        </form>
      </div>
    </div>
  </div>
</template>

<style scoped>
.settings-section h2 {
  font-size: 20px;
  font-weight: 700;
  margin-bottom: 4px;
}
.subtitle {
  color: var(--color-text-secondary);
  font-size: 14px;
}
.header-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 24px;
}

.members-table table {
  width: 100%;
  border-collapse: collapse;
}
.members-table th {
  text-align: left;
  padding: 12px 16px;
  background: var(--color-background);
  color: var(--color-text-secondary);
  font-weight: 600;
  font-size: 13px;
  border-bottom: 1px solid var(--color-border);
}
.members-table td {
  padding: 16px;
  border-bottom: 1px solid var(--color-border);
  font-size: 14px;
}
.badge {
  padding: 4px 10px;
  border-radius: 20px;
  font-size: 12px;
  font-weight: 600;
  text-transform: capitalize;
}
.badge.admin { background: var(--color-error-soft); color: var(--color-error); }
.badge.manager { background: var(--color-primary-soft); color: var(--color-primary); }
.badge.member { background: var(--color-success-soft); color: var(--color-success); }

.text-danger { color: var(--color-error); }
.role-select{min-height:40px;padding:6px 10px;border:1px solid var(--color-border);border-radius:9px;color:var(--color-text);background:var(--color-surface)}
.inline-action{margin-left:8px;border:0;color:var(--color-primary);background:none;font-weight:700;cursor:pointer}

.modal-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0,0,0,0.5);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 100;
}
.modal-content {
  background: var(--color-surface);
  width: 100%;
  max-width: 480px;
  border-radius: 16px;
  padding: 32px;
  box-shadow: 0 10px 30px rgba(0,0,0,0.2);
}
.modal-content h3 {
  margin-bottom: 24px;
}
.invite-form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}
.form-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}
.form-group label {
  font-size: 13px;
  font-weight: 600;
}
.form-group input, .form-group select {
  padding: 10px 12px;
  border: 1px solid var(--color-border);
  border-radius: 8px;
  background: var(--color-background);
  color: var(--color-text);
}
.modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 12px;
  margin-top: 16px;
}
.success-box {
  text-align: center;
  padding: 24px 0;
}
.password-box {
  margin-top: 16px;
  padding: 16px;
  background: var(--color-background);
  border-radius: 8px;
  border: 1px dashed var(--color-primary);
}
.password-box strong {
  display: block;
  font-size: 20px;
  font-family: monospace;
  margin-top: 8px;
  letter-spacing: 0.04em;
}
</style>
