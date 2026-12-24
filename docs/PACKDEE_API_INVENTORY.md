# Packdee API source inventory

Static source snapshot. Route registration, frontend call sites and likely database call sites are enumerated separately. Dynamic URL assembly and transitive handler calls require manual tracing. Line numbers refer to this audit snapshot.

## Go route registrations (97)

| Method | Route | Handler | Guard | Registration |
| --- | --- | --- | --- | --- |
| `GET` | `/health` | `inline health handler` | `public entry point` | `backend/internal/delivery/httpx/handler.go:90` |
| `POST` | `/auth/login` | `login` | `public entry point` | `backend/internal/delivery/httpx/handler.go:91` |
| `POST` | `/api/v1/admin/auth/login` | `adminLogin` | `public entry point` | `backend/internal/delivery/httpx/handler.go:92` |
| `POST` | `/auth/facebook/start` | `startFacebookLogin` | `public entry point` | `backend/internal/delivery/httpx/handler.go:93` |
| `POST` | `/auth/facebook/exchange` | `exchangeFacebookLogin` | `public entry point` | `backend/internal/delivery/httpx/handler.go:94` |
| `GET` | `/api/v1/meta/oauth/callback` | `completeMetaOAuth` | `public entry point` | `backend/internal/delivery/httpx/handler.go:95` |
| `GET` | `/api/v1/meta/webhook` | `verifyMetaWebhook` | `public entry point` | `backend/internal/delivery/httpx/handler.go:97` |
| `POST` | `/api/v1/meta/webhook` | `receiveMetaWebhook` | `public entry point` | `backend/internal/delivery/httpx/handler.go:98` |
| `GET` | `/auth/me` | `me` | `authenticated` | `backend/internal/delivery/httpx/handler.go:100` |
| `GET` | `/api/v1/accounts` | `accounts` | `authenticated` | `backend/internal/delivery/httpx/handler.go:101` |
| `GET` | `/api/v1/chat/history` | `getChatHistory` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:102` |
| `POST` | `/api/v1/chat/send` | `sendChatMessage` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:103` |
| `GET` | `/api/v1/chat/stream` | `chatStream` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:104` |
| `GET` | `/api/v1/leads` | `listLeads` | `customers:read` | `backend/internal/delivery/httpx/handler.go:105` |
| `GET` | `/api/v1/leads/settings` | `leadSettings` | `settings:read` | `backend/internal/delivery/httpx/handler.go:106` |
| `GET` | `/api/v1/leads/capi/health` | `capiHealth` | `settings:read` | `backend/internal/delivery/httpx/handler.go:107` |
| `PUT` | `/api/v1/leads/settings` | `saveLeadSettings` | `settings:update` | `backend/internal/delivery/httpx/handler.go:108` |
| `GET` | `/api/v1/settings/notifications` | `notificationPreferences` | `settings:read` | `backend/internal/delivery/httpx/handler.go:109` |
| `PUT` | `/api/v1/settings/notifications` | `saveNotificationPreferences` | `settings:update` | `backend/internal/delivery/httpx/handler.go:110` |
| `PATCH` | `/api/v1/leads/:id/read` | `markLeadRead` | `customers:update` | `backend/internal/delivery/httpx/handler.go:111` |
| `PUT` | `/api/v1/leads/:id/status` | `updateLeadStatus` | `customers:update` | `backend/internal/delivery/httpx/handler.go:112` |
| `PUT` | `/api/v1/leads/:id/details` | `updateLeadDetails` | `customers:update` | `backend/internal/delivery/httpx/handler.go:113` |
| `POST` | `/api/v1/storage/upload` | `UploadFile` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:116` |
| `GET` | `/api/v1/replies` | `GetReplySets` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:119` |
| `GET` | `/api/v1/replies/:id` | `GetReplySet` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:120` |
| `POST` | `/api/v1/replies` | `CreateReplySet` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:121` |
| `PUT` | `/api/v1/replies/:id` | `UpdateReplySet` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:122` |
| `DELETE` | `/api/v1/replies/:id` | `DeleteReplySet` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:123` |
| `PUT` | `/api/v1/replies/:id/items` | `UpdateReplyItems` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:124` |
| `GET` | `/api/v1/automation/rules` | `GetAutomationRules` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:127` |
| `POST` | `/api/v1/automation/rules` | `CreateAutomationRule` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:128` |
| `PUT` | `/api/v1/automation/rules/:id` | `UpdateAutomationRule` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:129` |
| `DELETE` | `/api/v1/automation/rules/:id` | `DeleteAutomationRule` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:130` |
| `GET` | `/api/v1/automations` | `GetAutomationFlows` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:131` |
| `POST` | `/api/v1/automations` | `CreateAutomationFlow` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:132` |
| `PUT` | `/api/v1/automations/:id` | `UpdateAutomationFlow` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:133` |
| `PATCH` | `/api/v1/automations/:id/status` | `UpdateAutomationFlowStatus` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:134` |
| `DELETE` | `/api/v1/automations/:id` | `DeleteAutomationFlow` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:135` |
| `GET` | `/api/v1/meta/pages` | `metaPages` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:137` |
| `GET` | `/api/v1/meta/whatsapp/signup/config` | `whatsAppSignupConfig` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:138` |
| `POST` | `/api/v1/meta/whatsapp/signup/complete` | `completeWhatsAppSignup` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:139` |
| `POST` | `/api/v1/meta/whatsapp/direct-connect` | `connectWhatsAppDirect` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:140` |
| `GET` | `/api/v1/meta/pages/:pageID/picture` | `metaPagePicture` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:141` |
| `POST` | `/api/v1/meta/oauth/start` | `startMetaOAuth` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:142` |
| `POST` | `/api/v1/meta/pages/connect` | `connectMetaPage` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:143` |
| `POST` | `/api/v1/meta/pages/disconnect` | `disconnectMetaPage` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:144` |
| `GET` | `/api/v1/meta/pages/:pageID/posts` | `metaPosts` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:145` |
| `GET` | `/api/v1/meta/ad-accounts` | `metaAdAccounts` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:146` |
| `GET` | `/api/v1/meta/ad-accounts/:adAccountID/campaigns` | `metaCampaigns` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:147` |
| `GET` | `/api/v1/meta/ad-accounts/:adAccountID/insights` | `metaAdsInsights` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:148` |
| `GET` | `/api/v1/meta/ad-accounts/:adAccountID/demographics` | `metaDemographics` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:149` |
| `GET` | `/api/v1/meta/ad-accounts/:adAccountID/audience/:adSetID` | `metaAudienceAnalysis` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:150` |
| `GET` | `/api/v1/meta/campaigns/:campaignID/ads` | `metaAds` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:151` |
| `PATCH` | `/api/v1/meta/ads/:entityType/:entityID/status` | `metaAdStatus` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:152` |
| `PATCH` | `/api/v1/meta/ads/:entityType/:entityID/budget` | `updateAdEntityBudget` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:153` |
| `GET` | `/api/v1/meta/ad-accounts/:adAccountID/strategy-settings` | `getAdStrategySettings` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:154` |
| `POST` | `/api/v1/meta/ad-accounts/:adAccountID/strategy-settings` | `saveAdStrategySettings` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:155` |
| `GET` | `/api/v1/meta/ad-accounts/:adAccountID/strategy-settings/history` | `getAdStrategySettingsHistory` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:156` |
| `GET` | `/api/v1/meta/ad-accounts/:adAccountID/performance-analysis` | `getAdPerformanceAnalysis` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:157` |
| `GET` | `/api/v1/products` | `products` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:158` |
| `POST` | `/api/v1/products` | `saveProduct` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:159` |
| `DELETE` | `/api/v1/products/:id` | `deleteProduct` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:160` |
| `GET` | `/api/v1/products/:id/stock` | `getProductStocks` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:161` |
| `POST` | `/api/v1/products/:id/stock` | `setProductStock` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:162` |
| `GET` | `/api/v1/warehouses` | `listWarehouses` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:165` |
| `POST` | `/api/v1/warehouses` | `createWarehouse` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:166` |
| `PUT` | `/api/v1/warehouses/:id` | `updateWarehouse` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:167` |
| `DELETE` | `/api/v1/warehouses/:id` | `deleteWarehouse` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:168` |
| `GET` | `/api/v1/orders` | `listOrders` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:171` |
| `POST` | `/api/v1/orders` | `createOrder` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:172` |
| `GET` | `/api/v1/orders/:id` | `getOrder` | `domain.ClaimPagesRead` | `backend/internal/delivery/httpx/handler.go:173` |
| `PUT` | `/api/v1/orders/:id/status` | `updateOrderStatus` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:174` |
| `DELETE` | `/api/v1/orders/:id` | `deleteOrder` | `domain.ClaimPagesConnect` | `backend/internal/delivery/httpx/handler.go:175` |
| `GET` | `/api/v1/team` | `teamList` | `users:read` | `backend/internal/delivery/httpx/handler.go:177` |
| `POST` | `/api/v1/team/invite` | `teamInvite` | `users:invite` | `backend/internal/delivery/httpx/handler.go:178` |
| `PUT` | `/api/v1/team/:userID` | `teamUpdateRole` | `users:update` | `backend/internal/delivery/httpx/handler.go:179` |
| `DELETE` | `/api/v1/team/:userID` | `teamRemove` | `users:remove` | `backend/internal/delivery/httpx/handler.go:180` |
| `GET` | `/api/v1/billing/plans` | `billingPlans` | `dashboard:read` | `backend/internal/delivery/httpx/handler.go:183` |
| `GET` | `/api/v1/billing/subscription` | `billingSubscription` | `billing:read` | `backend/internal/delivery/httpx/handler.go:184` |
| `POST` | `/api/v1/billing/checkout` | `billingCheckout` | `billing:read` | `backend/internal/delivery/httpx/handler.go:185` |
| `POST` | `/api/v1/billing/start-trial` | `billingStartTrial` | `billing:read` | `backend/internal/delivery/httpx/handler.go:186` |
| `POST` | `/api/v1/billing/select-free` | `billingSelectFree` | `billing:read` | `backend/internal/delivery/httpx/handler.go:187` |
| `GET` | `/api/v1/onboarding/status` | `onboardingStatus` | `dashboard:read` | `backend/internal/delivery/httpx/handler.go:188` |
| `GET` | `/api/v1/admin/overview` | `adminOverview` | `platform admin` | `backend/internal/delivery/httpx/handler.go:192` |
| `GET` | `/api/v1/admin/tenants` | `adminListTenants` | `platform admin` | `backend/internal/delivery/httpx/handler.go:193` |
| `GET` | `/api/v1/admin/pages` | `adminListPages` | `platform admin` | `backend/internal/delivery/httpx/handler.go:194` |
| `GET` | `/api/v1/admin/users` | `adminListUsers` | `platform admin` | `backend/internal/delivery/httpx/handler.go:195` |
| `PUT` | `/api/v1/admin/tenants/:id/status` | `adminSetTenantStatus` | `platform admin` | `backend/internal/delivery/httpx/handler.go:196` |
| `DELETE` | `/api/v1/admin/tenants/:id` | `adminDeleteTenant` | `platform admin` | `backend/internal/delivery/httpx/handler.go:197` |
| `GET` | `/api/v1/admin/transactions` | `adminListTransactions` | `platform admin` | `backend/internal/delivery/httpx/handler.go:198` |
| `POST` | `/api/v1/admin/transactions/:id/approve` | `adminApproveTransaction` | `platform admin` | `backend/internal/delivery/httpx/handler.go:199` |
| `POST` | `/api/v1/admin/transactions/:id/reject` | `adminRejectTransaction` | `platform admin` | `backend/internal/delivery/httpx/handler.go:200` |
| `GET` | `/api/v1/admin/plans` | `adminListPlans` | `platform admin` | `backend/internal/delivery/httpx/handler.go:201` |
| `POST` | `/api/v1/admin/plans` | `adminSavePlan` | `platform admin` | `backend/internal/delivery/httpx/handler.go:202` |
| `PUT` | `/api/v1/admin/plans/:id` | `adminSavePlan` | `platform admin` | `backend/internal/delivery/httpx/handler.go:203` |
| `DELETE` | `/api/v1/admin/plans/:id` | `adminDeletePlan` | `platform admin` | `backend/internal/delivery/httpx/handler.go:204` |
| `PUT` | `/api/v1/admin/tenants/:id/plan` | `adminSetTenantPlan` | `platform admin` | `backend/internal/delivery/httpx/handler.go:205` |

## Frontend API references (182)

| Location | Reference |
| --- | --- |
| `frontend/composables/useAuth.ts:9` | `const result = await $fetch<AuthResponse>('/api/auth/login', {` |
| `frontend/composables/useAuth.ts:23` | `const result = await requestFetch<AuthResponse>('/api/auth/me')` |
| `frontend/composables/useAuth.ts:34` | `const result = await $fetch<AuthResponse>('/api/auth/account', { method: 'POST', body: { accountId } })` |
| `frontend/composables/useAuth.ts:47` | `await $fetch('/api/auth/logout', { method: 'POST' })` |
| `frontend/composables/useWorkspacePlan.ts:32` | `const data = await $fetch<WorkspacePlanInfo>('/api/proxy/api/v1/onboarding/status')` |
| `frontend/pages/ads-battle.vue:81` | `$fetch<ItemsResponse<Product>>('/api/proxy/api/v1/products').catch(() => ({ items: [] })),` |
| `frontend/pages/ads-battle.vue:82` | `$fetch<ItemsResponse<AutomationFlow>>('/api/proxy/api/v1/automations').catch(() => ({ items: [] })),` |
| `frontend/pages/ads-battle.vue:1275` | `const result = await $fetch<{ items: MetaAdAccount[] }>('/api/proxy/api/v1/meta/ad-accounts')` |
| `frontend/pages/ads-battle.vue:1293` | `$fetch<{ items: MetaCampaign[] }>(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/campaigns&#96;),` |
| `frontend/pages/ads-battle.vue:1294` | `$fetch<MetaInsightsReport>(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/insights?${query.toString()}&#96;),` |
| `frontend/pages/ads-battle.vue:1295` | `$fetch<MetaDemographicsReport>(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/demographics?since=${since.value}&until=${until.value}&#96;).catch(() => null),` |
| `frontend/pages/ads-battle.vue:1312` | `await $fetch(&#96;/api/proxy/api/v1/meta/ads/${item.entityType}/${encodeURIComponent(item.entityId)}/status&#96;, { method: 'PATCH', body: { status } })` |
| `frontend/pages/ads-battle.vue:1339` | `await $fetch(&#96;/api/proxy/api/v1/meta/ads/${item.entityType}/${encodeURIComponent(item.entityId)}/status&#96;, { method: 'PATCH', body: { status: 'PAUSED' } })` |
| `frontend/pages/ads-battle.vue:1383` | `await $fetch(&#96;/api/proxy/api/v1/meta/ads/${entityType}/${encodeURIComponent(targetId)}/budget&#96;, {` |
| `frontend/pages/ads-battle.vue:1408` | `const res = await $fetch<any>('/api/proxy/api/v1/orders').catch(() => ({ items: [] }))` |
| `frontend/pages/ads-intelligence.vue:280` | `const result = await $fetch<{ items: MetaAdAccount[] }>('/api/proxy/api/v1/meta/ad-accounts')` |
| `frontend/pages/ads-intelligence.vue:300` | `$fetch<{ items: MetaCampaign[] }>(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/campaigns&#96;),` |
| `frontend/pages/ads-intelligence.vue:301` | `$fetch<PerformanceAnalysisReport>(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/performance-analysis?${query.toString()}&#96;),` |
| `frontend/pages/ads-intelligence.vue:350` | `await $fetch(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/strategy-settings&#96;, {` |
| `frontend/pages/ads-intelligence.vue:369` | `const res = await $fetch<{ items: AdStrategySettings[] }>(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/strategy-settings/history&#96;)` |
| `frontend/pages/ads-intelligence.vue:384` | `await $fetch(&#96;/api/proxy/api/v1/meta/ads/${item.entityType}/${encodeURIComponent(item.entityId)}/status&#96;, {` |
| `frontend/pages/ads-intelligence.vue:415` | `await $fetch(&#96;/api/proxy/api/v1/meta/ads/${targetBudgetItem.value.entityType}/${encodeURIComponent(targetBudgetItem.value.entityId)}/budget&#96;, {` |
| `frontend/pages/ads-intelligence.vue:439` | `audienceByAdSet[adSetID] = await $fetch<MetaAudienceAnalysis>(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/audience/${encodeURIComponent(adSetID)}&#96;)` |
| `frontend/pages/ads.vue:208` | `$fetch<ItemsResponse<Product>>('/api/proxy/api/v1/products').catch(() => ({ items: [] })),` |
| `frontend/pages/ads.vue:209` | `$fetch<ItemsResponse<AutomationFlow>>('/api/proxy/api/v1/automations').catch(() => ({ items: [] })),` |
| `frontend/pages/ads.vue:1309` | `const result = await $fetch<{ items: MetaAdAccount[] }>('/api/proxy/api/v1/meta/ad-accounts')` |
| `frontend/pages/ads.vue:1325` | `$fetch<{ items: MetaCampaign[] }>(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/campaigns&#96;),` |
| `frontend/pages/ads.vue:1326` | `$fetch<MetaInsightsReport>(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/insights?${query.toString()}&#96;),` |
| `frontend/pages/ads.vue:1347` | `audienceByAdSet[adSetID] = await $fetch<MetaAudienceAnalysis>(&#96;/api/proxy/api/v1/meta/ad-accounts/${encodeURIComponent(adAccountId.value)}/audience/${encodeURIComponent(adSetID)}&#96;)` |
| `frontend/pages/ads.vue:1386` | `await $fetch(&#96;/api/proxy/api/v1/meta/ads/${item.entityType}/${encodeURIComponent(item.entityId)}/status&#96;, { method: 'PATCH', body: { status } })` |
| `frontend/pages/ads.vue:1482` | `await $fetch(&#96;/api/proxy/api/v1/meta/ads/${targetType}/${encodeURIComponent(targetId)}/budget&#96;, {` |
| `frontend/pages/ads.vue:1854` | `await $fetch(&#96;/api/proxy/api/v1/meta/ads/${targetType}/${encodeURIComponent(targetId)}/budget&#96;, {` |
| `frontend/pages/ads.vue:1868` | `await $fetch(&#96;/api/proxy/api/v1/meta/ads/${item.entityType}/${encodeURIComponent(item.entityId)}/status&#96;, {` |
| `frontend/pages/auto-replies.vue:10` | `const { data: pageData, pending: pagePending, error: pageError, refresh: refreshPages } = await useApi<ItemsResponse<MetaPage & { category?: string; tokenReady?: boolean; pictureUrl?: string }>>('/proxy/api/v1/meta/pages')` |
| `frontend/pages/auto-replies.vue:11` | `const { data: productData, pending: productPending, error: productError, refresh: refreshProducts } = await useApi<ItemsResponse<Product>>('/proxy/api/v1/products')` |
| `frontend/pages/auto-replies.vue:12` | `const { data: setData, pending: setPending, error: setError, refresh: refreshSets } = await useApi<ReplySet[]>('/proxy/api/v1/replies')` |
| `frontend/pages/auto-replies.vue:13` | `const { data: flowData, pending: flowPending, error: flowError, refresh: refreshFlows } = await useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations')` |
| `frontend/pages/auto-replies.vue:188` | `async function fetchItems<T>(path: string) { return (await $fetch<ItemsResponse<T>>('/api/proxy/api/v1/meta/' + path)).items &#124;&#124; [] }` |
| `frontend/pages/auto-replies.vue:239` | `const url = '/api/proxy/api/v1/automations' + (editingId ? '/' + encodeURIComponent(editingId) : '')` |
| `frontend/pages/auto-replies.vue:262` | `await $fetch('/api/proxy/api/v1/automations/' + encodeURIComponent(flow.id) + '/status', { method: 'PATCH', body: { isActive: active } })` |
| `frontend/pages/auto-replies.vue:272` | `await $fetch('/api/proxy/api/v1/automations/' + encodeURIComponent(flow.id), { method: 'DELETE' })` |
| `frontend/pages/index.vue:24` | `const { data: pageData, pending: pagePending, error: pageError, refresh: refreshPages } = await useApi<ItemsResponse<MetaPage>>('/proxy/api/v1/meta/pages')` |
| `frontend/pages/index.vue:25` | `const { data: productData, pending: productPending, error: productError, refresh: refreshProducts } = await useApi<ItemsResponse<Product>>('/proxy/api/v1/products')` |
| `frontend/pages/index.vue:26` | `const { data: replyData, pending: replyPending, error: replyError, refresh: refreshReplies } = await useApi<ReplySet[]>('/proxy/api/v1/replies')` |
| `frontend/pages/index.vue:27` | `const { data: automationData, pending: automationPending, error: automationError, refresh: refreshAutomations } = await useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations')` |
| `frontend/pages/index.vue:28` | `const { refresh: refreshLeads } = await useApi<{ items: Lead[] }>('/proxy/api/v1/leads')` |
| `frontend/pages/leads.vue:117` | `const { data, pending, error, refresh } = await useApi<{ items: Lead[] }>('/proxy/api/v1/leads')` |
| `frontend/pages/leads.vue:118` | `const { data: productData } = await useApi<ItemsResponse<Product>>('/proxy/api/v1/products')` |
| `frontend/pages/leads.vue:119` | `const { data: config, refresh: refreshConfig } = await useApi<any>('/proxy/api/v1/leads/settings')` |
| `frontend/pages/leads.vue:120` | `const { data: capiHealth, refresh: refreshCAPIHealth } = await useApi<CAPIHealth>('/proxy/api/v1/leads/capi/health')` |
| `frontend/pages/leads.vue:201` | `await $fetch('/api/proxy/api/v1/leads/settings', {` |
| `frontend/pages/leads.vue:217` | `await $fetch(&#96;/api/proxy/api/v1/leads/${lead.id}/read&#96;, { method: 'PATCH' })` |
| `frontend/pages/leads.vue:224` | `await $fetch(&#96;/api/proxy/api/v1/leads/${senderId}/status&#96;, {` |
| `frontend/pages/leads.vue:257` | `evtSource = new EventSource('/api/proxy/api/v1/chat/stream')` |
| `frontend/pages/live-chat.vue:53` | `const { data: replySetsData } = await useApi<ReplySet[]>('/proxy/api/v1/replies')` |
| `frontend/pages/live-chat.vue:54` | `const { data: productsData } = await useApi<ItemsResponse<Product>>('/proxy/api/v1/products')` |
| `frontend/pages/live-chat.vue:55` | `const { data: warehouseData } = await useApi<ItemsResponse<Warehouse>>('/proxy/api/v1/warehouses').catch(() => ({ value: { items: [] } } as any))` |
| `frontend/pages/live-chat.vue:56` | `const { data: teamData } = await useApi<any[]>('/proxy/api/v1/team').catch(() => ({ value: [] } as any))` |
| `frontend/pages/live-chat.vue:365` | `await $fetch(&#96;/api/proxy/api/v1/leads/${senderId}/status&#96;, {` |
| `frontend/pages/live-chat.vue:404` | `const res = await $fetch<{ status: string; lead: Lead }>(&#96;/api/proxy/api/v1/leads/${senderId}/details&#96;, {` |
| `frontend/pages/live-chat.vue:751` | `const createdOrder = await $fetch<Order>('/api/proxy/api/v1/orders', {` |
| `frontend/pages/live-chat.vue:842` | `const res = await $fetch<{ status: string; reply_set_sent?: boolean; reply_set_name?: string; items_count?: number }>('/api/proxy/api/v1/chat/send', {` |
| `frontend/pages/live-chat.vue:943` | `const uploadRes = await $fetch<{ url: string }>('/api/proxy/api/v1/storage/upload', {` |
| `frontend/pages/live-chat.vue:952` | `await $fetch('/api/proxy/api/v1/chat/send', {` |
| `frontend/pages/live-chat.vue:1014` | `$fetch<{items: ChatMessage[]}>('/api/proxy/api/v1/chat/history').catch(()=>({items:[]})),` |
| `frontend/pages/live-chat.vue:1015` | `$fetch<{items: Lead[]}>('/api/proxy/api/v1/leads').catch(()=>({items:[]}))` |
| `frontend/pages/live-chat.vue:1034` | `const url = '/api/proxy/api/v1/chat/stream'` |
| `frontend/pages/live-chat.vue:1036` | `const es = new EventSource(url)` |
| `frontend/pages/login.vue:38` | `const result = await $fetch<{ authorizationUrl: string }>('/api/auth/facebook/start', { method: 'POST' })` |
| `frontend/pages/login.vue:62` | `await $fetch('/api/auth/login', {` |
| `frontend/pages/meta-pages.vue:16` | `const { data, pending, error, refresh } = await useApi<PageList>('/proxy/api/v1/meta/pages')` |
| `frontend/pages/meta-pages.vue:17` | `const { data: automationData } = await useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations')` |
| `frontend/pages/meta-pages.vue:18` | `const { data: productData } = await useApi<ItemsResponse<Product>>('/proxy/api/v1/products')` |
| `frontend/pages/meta-pages.vue:19` | `const { data: replySetData } = await useApi<ReplySet[]>('/proxy/api/v1/replies')` |
| `frontend/pages/meta-pages.vue:20` | `const { data: subData } = await useApi<any>('/proxy/api/v1/billing/subscription').catch(() => ({ data: ref(null) }))` |
| `frontend/pages/meta-pages.vue:94` | `const pagePictureUrl=(page:MetaPage)=>page.category.toLowerCase().includes('whatsapp') ? (page.pictureUrl&#124;&#124;'') : &#96;https://graph.facebook.com/v20.0/${page.id}/picture?type=normal&#96;;//&#96;/api/meta/page-picture/${encodeURIComponent(page.id)}?attempt=${pictureAttempts.value[page.id]&#124;&#124;0}&#96;` |
| `frontend/pages/meta-pages.vue:108` | `const result=await $fetch<OAuthStart>('/api/proxy/api/v1/meta/oauth/start',{method:'POST',body:{permissions:selectedPermissions.value},timeout:10000})` |
| `frontend/pages/meta-pages.vue:130` | `try{await $fetch(&#96;/api/proxy/api/v1/meta/pages/${enabled?'connect':'disconnect'}&#96;,{method:'POST',body:{pageId:page.id}});await refresh();await refreshPlanStatus();messageType.value='success';message.value=&#96;${page.name}: ${enabled?'ເປີດການໃຊ້ງານສຳເລັດ':'ປິດການໃຊ້ງານສຳເລັດ'}.&#96;}` |
| `frontend/pages/meta-pages.vue:165` | `const results=await Promise.allSettled(chosen.map(pageId=>$fetch('/api/proxy/api/v1/meta/pages/connect',{method:'POST',body:{pageId}})))` |
| `frontend/pages/meta-pages.vue:239` | `await $fetch('/api/proxy/api/v1/meta/whatsapp/signup/complete',{` |
| `frontend/pages/meta-pages.vue:263` | `const config=await $fetch<WhatsAppSignupConfig>('/api/proxy/api/v1/meta/whatsapp/signup/config')` |
| `frontend/pages/meta-pages.vue:310` | `await $fetch('/api/proxy/api/v1/meta/whatsapp/direct-connect',{` |
| `frontend/pages/meta-pages.vue:333` | `void $fetch<WhatsAppSignupConfig>('/api/proxy/api/v1/meta/whatsapp/signup/config').then(config=>{whatsAppConfig.value=config}).catch(()=>{})` |
| `frontend/pages/orders/index.vue:13` | `const { data: ordersData, pending, error, refresh } = await useApi<ItemsResponse<Order>>('/proxy/api/v1/orders')` |
| `frontend/pages/orders/index.vue:14` | `const { data: warehousesData } = await useApi<ItemsResponse<Warehouse>>('/proxy/api/v1/warehouses')` |
| `frontend/pages/orders/index.vue:15` | `const { data: productsData } = await useApi<ItemsResponse<Product>>('/proxy/api/v1/products')` |
| `frontend/pages/orders/index.vue:16` | `const { data: pagesData } = await useApi<ItemsResponse<MetaPage>>('/proxy/api/v1/meta/pages')` |
| `frontend/pages/orders/index.vue:484` | `const created = await $fetch<Order>('/api/proxy/api/v1/orders', {` |
| `frontend/pages/orders/index.vue:576` | `await $fetch(&#96;/api/proxy/api/v1/orders/${statusForm.orderId}/status&#96;, {` |
| `frontend/pages/products/index.vue:12` | `const { data, pending, error, refresh } = await useApi<ItemsResponse<Product>>('/proxy/api/v1/products')` |
| `frontend/pages/products/index.vue:13` | `const { data: automationData } = await useApi<ItemsResponse<AutomationFlow>>('/proxy/api/v1/automations')` |
| `frontend/pages/products/index.vue:14` | `const { data: warehouseData } = await useApi<ItemsResponse<Warehouse>>('/proxy/api/v1/warehouses')` |
| `frontend/pages/products/index.vue:301` | `await $fetch(&#96;/api/proxy/api/v1/products/${productToDelete.value.id}&#96;, { method: 'DELETE' })` |
| `frontend/pages/products/index.vue:333` | `const result = await $fetch<{ url: string }>('/api/proxy/api/v1/storage/upload', { method: 'POST', body: formData })` |
| `frontend/pages/products/index.vue:349` | `await $fetch('/api/proxy/api/v1/products', {` |
| `frontend/pages/products/index.vue:399` | `const res = await $fetch<ItemsResponse<WarehouseStock>>(&#96;/api/proxy/api/v1/products/${product.id}/stock&#96;)` |
| `frontend/pages/products/index.vue:425` | `await $fetch(&#96;/api/proxy/api/v1/products/${selectedProductForStock.value.id}/stock&#96;, {` |
| `frontend/pages/products/index.vue:436` | `const res = await $fetch<ItemsResponse<WarehouseStock>>(&#96;/api/proxy/api/v1/products/${selectedProductForStock.value.id}/stock&#96;)` |
| `frontend/pages/products/index.vue:455` | `const res = await $fetch<ItemsResponse<WarehouseStock>>(&#96;/api/proxy/api/v1/products/${product.id}/stock&#96;)` |
| `frontend/pages/replies/[id].vue:13` | `const { data: replySet, pending, error, refresh } = await useApi<ReplySet>(&#96;/proxy/api/v1/replies/${String(route.params.id)}&#96;)` |
| `frontend/pages/replies/[id].vue:200` | `const result = await $fetch<{ url: string }>('/api/proxy/api/v1/storage/upload', { method: 'POST', body: formData })` |
| `frontend/pages/replies/[id].vue:219` | `await $fetch(&#96;/api/proxy/api/v1/replies/${replySet.value.id}&#96;, {` |
| `frontend/pages/replies/[id].vue:224` | `await $fetch(&#96;/api/proxy/api/v1/replies/${replySet.value.id}/items&#96;, {` |
| `frontend/pages/replies/index.vue:11` | `const { data: setData, pending, error, refresh } = await useApi<ReplySet[]>('/proxy/api/v1/replies')` |
| `frontend/pages/replies/index.vue:66` | `const created = await $fetch<ReplySet>('/api/proxy/api/v1/replies', {` |
| `frontend/pages/replies/index.vue:91` | `await $fetch(&#96;/api/proxy/api/v1/replies/${setToDelete.value.id}&#96;, { method: 'DELETE' })` |
| `frontend/pages/settings/billing.vue:52` | `$fetch<Plan[]>('/api/proxy/api/v1/billing/plans'),` |
| `frontend/pages/settings/billing.vue:53` | `$fetch<Subscription>('/api/proxy/api/v1/billing/subscription'),` |
| `frontend/pages/settings/billing.vue:54` | `$fetch<{ items: MetaPage[] }>('/api/proxy/api/v1/meta/pages').catch(() => ({ items: [] }))` |
| `frontend/pages/settings/billing.vue:144` | `const res = await $fetch<{ url?: string; path?: string }>('/api/proxy/api/v1/storage/upload', {` |
| `frontend/pages/settings/billing.vue:181` | `await $fetch('/api/proxy/api/v1/billing/checkout', {` |
| `frontend/pages/settings/notifications.vue:11` | `const { data, pending, error, refresh } = useApi<NotificationResponse>('/proxy/api/v1/settings/notifications')` |
| `frontend/pages/settings/notifications.vue:86` | `const result = await $fetch<NotificationResponse>('/api/proxy/api/v1/settings/notifications', {` |
| `frontend/pages/settings/team.vue:22` | `members.value = await fetchApi('/api/proxy/api/v1/team') as any[]` |
| `frontend/pages/settings/team.vue:36` | `await fetchApi(&#96;/api/proxy/api/v1/team/${member.user.id}&#96;, { method: 'PUT', body: { role } })` |
| `frontend/pages/settings/team.vue:49` | `const res = await fetchApi('/api/proxy/api/v1/team/invite', {` |
| `frontend/pages/settings/team.vue:80` | `await fetchApi(&#96;/api/proxy/api/v1/team/${id}&#96;, { method: 'DELETE' })` |
| `frontend/pages/warehouses/index.vue:12` | `const { data, pending, error, refresh } = await useApi<ItemsResponse<Warehouse>>('/proxy/api/v1/warehouses')` |
| `frontend/pages/warehouses/index.vue:106` | `await $fetch('/api/proxy/api/v1/warehouses', {` |
| `frontend/pages/warehouses/index.vue:138` | `await $fetch(&#96;/api/proxy/api/v1/warehouses/${warehouseToDelete.value.id}&#96;, {` |
| `frontend/server/middleware/security.ts:4` | `if (!event.path.startsWith('/api/')) return` |
| `frontend/v2/components/AutomationEditor.vue:8` | `const flows = useResource<ItemsResponse<AutomationFlow>>('automations')` |
| `frontend/v2/components/AutomationEditor.vue:9` | `const pages = useResource<ItemsResponse<MetaPage & { tokenReady?: boolean; category?: string }>>('meta/pages')` |
| `frontend/v2/components/AutomationEditor.vue:10` | `const products = useResource<ItemsResponse<Product>>('products')` |
| `frontend/v2/components/AutomationEditor.vue:11` | `const replies = useResource<ReplySet[]>('replies')` |
| `frontend/v2/components/AutomationEditor.vue:102` | `const fetchItems = async <T,>(path: string) => (await $fetch<ItemsResponse<T>>(apiPath('meta/' + path))).items &#124;&#124; []` |
| `frontend/v2/components/AutomationEditor.vue:142` | `const saved = await $fetch<AutomationFlow>(apiPath('automations' + (props.id ? '/' + encodeURIComponent(props.id) : '')), {` |
| `frontend/v2/components/ProductEditor.vue:6` | `const resource = props.id ? useResource<ItemsResponse<Product>>('products') : null` |
| `frontend/v2/components/ProductEditor.vue:47` | `await $fetch(apiPath('products'), {` |
| `frontend/v2/components/ProductStock.vue:6` | `const { data, status, refresh } = useResource<ItemsResponse<WarehouseStock>>(path)` |
| `frontend/v2/components/ProductStock.vue:7` | `const { data: locations } = useResource<ItemsResponse<Warehouse>>('warehouses')` |
| `frontend/v2/components/ProductStock.vue:31` | `await $fetch(apiPath(path), { method: 'POST', body: { warehouseId: workspace.value, quantity: Number(quantity.value), alertThreshold: Number(threshold.value) } })` |
| `frontend/v2/components/ReplyEditor.vue:8` | `const resource = props.id ? useResource<ReplySet>(path()) : null` |
| `frontend/v2/components/ReplyEditor.vue:48` | `draftId.value = (await $fetch<ReplySet>(apiPath('replies'), { method: 'POST', body: { name: trimmed } })).id` |
| `frontend/v2/components/ReplyEditor.vue:51` | `await $fetch(apiPath(path()), { method: 'PUT', body: { name: trimmed } })` |
| `frontend/v2/components/ReplyEditor.vue:54` | `await $fetch(apiPath(path() + '/items'), { method: 'PUT', body: { items: items.value.map((item, orderIndex) => ({ ...item, orderIndex, content: item.content.trim() })) } })` |
| `frontend/v2/components/WarehouseScreen.vue:6` | `const resource = props.id ? useResource<ItemsResponse<Warehouse>>('warehouses') : null` |
| `frontend/v2/components/WarehouseScreen.vue:26` | `await $fetch(apiPath(detail.slice(1)), { method: 'DELETE' })` |
| `frontend/v2/components/WarehouseScreen.vue:28` | `const result = await $fetch<Warehouse>(apiPath(props.id ? detail.slice(1) : 'warehouses'), {` |
| `frontend/v2/composables/useResource.ts:1` | `export function apiPath(path: string) {` |
| `frontend/v2/composables/useResource.ts:2` | `return '/api/proxy/api/v1/' + path` |
| `frontend/v2/composables/useResource.ts:11` | `export function useResource<T>(path: string) {` |
| `frontend/v2/composables/useResource.ts:13` | `return useFetch<T>(apiPath(path), {` |
| `frontend/v2/composables/useResource.ts:24` | `return (await $fetch<{ url: string }>(apiPath('storage/upload'), { method: 'POST', body })).url` |
| `frontend/v2/composables/useSession.ts:11` | `session.value = await $fetch<AuthResponse>('/api/auth/me', { retry: 0 })` |
| `frontend/v2/composables/useSession.ts:14` | `session.value = await $fetch<AuthResponse>('/api/auth/login', { method: 'POST', body: { email, password } })` |
| `frontend/v2/composables/useSession.ts:18` | `await $fetch('/api/auth/account', { method: 'POST', body: { accountId } })` |
| `frontend/v2/composables/useSession.ts:22` | `await $fetch('/api/auth/logout', { method: 'POST' })` |
| `frontend/v2/pages/auto-replies/[id]/index.vue:7` | `const { data, status, refresh } = useResource<ItemsResponse<AutomationFlow>>('automations')` |
| `frontend/v2/pages/auto-replies/[id]/index.vue:8` | `const { data: pages } = useResource<ItemsResponse<MetaPage>>('meta/pages')` |
| `frontend/v2/pages/auto-replies/[id]/index.vue:25` | `await $fetch(apiPath(path), { method: 'DELETE' })` |
| `frontend/v2/pages/auto-replies/[id]/index.vue:28` | `await $fetch(apiPath(path + '/status'), { method: 'PATCH', body: { isActive: !flow.value.isActive } })` |
| `frontend/v2/pages/auto-replies/index.vue:5` | `const { data, status, refresh } = useResource<ItemsResponse<AutomationFlow>>('automations')` |
| `frontend/v2/pages/auto-replies/index.vue:6` | `const { data: pages } = useResource<ItemsResponse<MetaPage>>('meta/pages')` |
| `frontend/v2/pages/index.vue:4` | `const products = can('pages:read') ? useResource<ItemsResponse<Product>>('products') : null` |
| `frontend/v2/pages/index.vue:5` | `const rules = can('pages:read') ? useResource<ItemsResponse<AutomationFlow>>('automations') : null` |
| `frontend/v2/pages/index.vue:6` | `const pages = can('pages:read') ? useResource<ItemsResponse<MetaPage>>('meta/pages') : null` |
| `frontend/v2/pages/meta-pages/[id].vue:6` | `const { data, status, refresh } = useResource<ItemsResponse<MetaPage & { category?: string; tokenReady?: boolean }>>('meta/pages')` |
| `frontend/v2/pages/meta-pages/[id].vue:16` | `await $fetch(apiPath('meta/pages/' + (page.value.connected ? 'disconnect' : 'connect')), { method: 'POST', body: { pageId: id } })` |
| `frontend/v2/pages/meta-pages/connect.vue:23` | `const result = await $fetch<{ authorizationUrl: string }>(apiPath('meta/oauth/start'), {` |
| `frontend/v2/pages/meta-pages/connect.vue:28` | `await $fetch(apiPath('meta/whatsapp/direct-connect'), {` |
| `frontend/v2/pages/meta-pages/index.vue:5` | `const { data, status, refresh } = useResource<ItemsResponse<MetaPage & { category?: string; pictureUrl?: string }>>('meta/pages')` |
| `frontend/v2/pages/orders/[id]/edit.vue:7` | `const { data, status, refresh } = useResource<Order>(path)` |
| `frontend/v2/pages/orders/[id]/edit.vue:25` | `await $fetch(apiPath(path + '/status'), { method: 'PUT', body: form })` |
| `frontend/v2/pages/orders/[id]/index.vue:6` | `const { data, status, refresh } = useResource<Order>('orders/' + id)` |
| `frontend/v2/pages/orders/index.vue:5` | `const { data, status, refresh } = useResource<ItemsResponse<Order>>('orders')` |
| `frontend/v2/pages/orders/new.vue:5` | `const products = useResource<ItemsResponse<Product>>('products')` |
| `frontend/v2/pages/orders/new.vue:6` | `const warehouses = useResource<ItemsResponse<Warehouse>>('warehouses')` |
| `frontend/v2/pages/orders/new.vue:7` | `const pages = useResource<ItemsResponse<MetaPage>>('meta/pages')` |
| `frontend/v2/pages/orders/new.vue:39` | `const result = await $fetch<Order>(apiPath('orders'), {` |
| `frontend/v2/pages/products/[id]/index.vue:6` | `const { data, status, refresh } = useResource<ItemsResponse<Product>>('products')` |
| `frontend/v2/pages/products/[id]/index.vue:15` | `await $fetch(apiPath('products/' + encodeURIComponent(id)), { method: 'DELETE' })` |
| `frontend/v2/pages/products/index.vue:5` | `const { data, status, refresh } = useResource<ItemsResponse<Product>>('products')` |
| `frontend/v2/pages/replies/[id]/index.vue:6` | `const { data, status, refresh } = useResource<ReplySet>(path)` |
| `frontend/v2/pages/replies/[id]/index.vue:15` | `await $fetch(apiPath(path), { method: 'DELETE' })` |
| `frontend/v2/pages/replies/index.vue:5` | `const { data, status, refresh } = useResource<ReplySet[]>('replies')` |
| `frontend/v2/pages/settings/invite.vue:14` | `result.value = await $fetch(apiPath('team/invite'), { method: 'POST', body: form })` |
| `frontend/v2/pages/settings/notifications.vue:5` | `const { data, status, refresh } = useResource<{ items: Preference[] }>('settings/notifications')` |
| `frontend/v2/pages/settings/notifications.vue:26` | `const result = await $fetch<{ items: Preference[] }>(apiPath('settings/notifications'), { method: 'PUT', body: { items: items.value } })` |
| `frontend/v2/pages/settings/team.vue:5` | `const { data, status, refresh } = useResource<Member[]>('team')` |
| `frontend/v2/pages/settings/team.vue:26` | `await $fetch(apiPath('team/' + encodeURIComponent(member.user.id)), { method: action, body: role ? { role } : undefined })` |
| `frontend/v2/pages/warehouses/index.vue:5` | `const { data, status, refresh } = useResource<ItemsResponse<Warehouse>>('warehouses')` |

## Backend service and repository source files (30)

| Source | Functions and lines | Candidate persistence lines |
| --- | --- | --- |
| `backend/internal/usecase/ad_analyzer.go` | `NewAdAnalyzer` 21, `GetActiveStrategySettings` 45, `SaveStrategySettings` 83, `ListStrategySettingsHistory` 134, `AnalyzePerformance` 248, `ClassifyAdDecision` 643 | 101, 125, 465 |
| `backend/internal/usecase/admin.go` | `NewAdmin` 21, `Overview` 37, `ListTenants` 41, `ListAllPages` 45, `ListAllUsers` 49, `SetTenantStatus` 53, `DeleteTenant` 57, `ListTransactions` 61, `ApproveTransaction` 65, `RejectTransaction` 123, `IsSuperAdmin` 134, `Login` 138, `ListPlans` 160, `SavePlan` 164, `DeletePlan` 177, `SetTenantPlan` 184 | — |
| `backend/internal/usecase/auth.go` | `NewAuth` 31, `Login` 41, `LoginByUserID` 66, `Me` 91, `Membership` 108, `LoginOrCreateByFacebook` 138 | — |
| `backend/internal/usecase/automation.go` | `NewAutomation` 23, `CreateRule` 27, `GetRules` 69, `GetRule` 73, `UpdateRule` 86, `DeleteRule` 125, `activeRulesForTrigger` 136, `FindActiveRuleForTrigger` 156, `GetKeywordRules` 164, `validTriggerType` 168, `validLegacyTriggerType` 176, `CreateFlow` 184, `prepareFlow` 194, `GetFlows` 244, `GetFlow` 248, `UpdateFlow` 259, `SetFlowStatus` 278, `DeleteFlow` 308 | — |
| `backend/internal/usecase/billing.go` | `NewBilling` 18, `ListPlans` 22, `GetSubscription` 26, `StartTrial` 45, `SelectFree` 87, `Checkout` 133 | — |
| `backend/internal/usecase/chat_stream.go` | `NewChatStream` 33, `Subscribe` 40, `Unsubscribe` 53, `Broadcast` 66, `GetHistory` 86 | — |
| `backend/internal/usecase/inventory.go` | `NewInventory` 19, `EnsureDefaultWarehouse` 48, `ListWarehouses` 84, `CreateWarehouse` 91, `UpdateWarehouse` 133, `DeleteWarehouse` 175, `GetProductStocks` 186, `SetProductStock` 195 | 50, 59, 78, 87, 119, 121, 125, 135, 159, 161, 166, 171, 177, 183, 197, 204, 215, 221, 235 |
| `backend/internal/usecase/leads.go` | `NewLeads` 66, `CaptureLead` 69, `capture` 73, `List` 143, `GetLeadBySender` 149, `Settings` 157, `SaveSettings` 166, `MarkRead` 201, `CAPIHealth` 205, `ProcessFollowUps` 258, `sendCAPI` 286, `UpdateLeadDetails` 340, `UpdateStatus` 435 | 79, 86, 100, 108, 111, 118, 123, 145, 151, 162, 182, 183, 186, 194, 202, 216, 232, 260, 263, 266, 282, 289, 293, 294, 303, 310, 326, 336, 342, 376, 411 |
| `backend/internal/usecase/meta.go` | `NewMeta` 20, `AuthorizationURL` 27, `CompleteAuthorization` 30, `AttachAccount` 37, `ListPages` 43, `WhatsAppDiagnostics` 46, `WhatsAppSignupConfig` 49, `CompleteWhatsAppSignup` 52, `ConnectWhatsAppDirect` 59, `PagePicture` 65, `ConnectPage` 71, `DisconnectPage` 116, `ListPosts` 123, `ListAdAccounts` 129, `ListCampaigns` 132, `ListAds` 138, `AdsInsights` 144, `Demographics` 162, `AudienceAnalysis` 168, `UpdateAdEntityStatus` 174, `UpdateAdEntityBudget` 185, `VerifyWebhook` 195, `ReceiveWebhook` 196, `SendMessage` 200, `SendSenderAction` 204, `SendMedia` 208 | — |
| `backend/internal/usecase/notification_preferences.go` | `NewNotificationPreferences` 23, `List` 43, `Save` 63 | 45, 76 |
| `backend/internal/usecase/orders.go` | `NewOrders` 23, `ListOrders` 75, `GetOrder` 90, `CreateOrder` 103, `UpdateOrderStatus` 404, `DeleteOrder` 479 | 82, 86, 150, 152, 161, 200, 212, 216, 249, 317, 322, 362, 364, 405, 407, 408, 469, 480 |
| `backend/internal/usecase/product.go` | `NewProduct` 16, `ListProducts` 20, `SaveProduct` 24, `GetProduct` 50, `DeleteProduct` 54 | — |
| `backend/internal/usecase/reply.go` | `NewReply` 26, `CreateSet` 30, `GetSets` 64, `FindSetByTrigger` 72, `GetSet` 116, `UpdateSet` 130, `normalizeReplySetCode` 162, `generatedReplySetCode` 166, `ensureCodeAvailable` 188, `ensureNameAvailable` 201, `DeleteSet` 214, `UpdateItems` 223, `GetReplySetItems` 252 | — |
| `backend/internal/usecase/storage.go` | `NewStorageUseCase` 18, `UploadFile` 25, `DeleteFile` 154, `GetPublicURL` 162, `StripPublicURL` 170 | — |
| `backend/internal/usecase/team.go` | `NewTeam` 19, `ListMembers` 34, `InviteMember` 38, `UpdateRole` 67, `RemoveMember` 72 | — |
| `backend/internal/infrastructure/repository/gorm_admin.go` | `GetPlatformOverview` 15, `ListTenants` 57, `ListAllPages` 170, `ListAllUsers` 196, `SetTenantStatus` 222, `DeleteTenant` 233, `ListAdminTransactions` 253, `GetTransaction` 284, `ApproveTransaction` 305, `RejectTransaction` 316, `IsUserSuperAdmin` 328, `ListAdminPlans` 336, `SavePlan` 362, `DeletePlan` 396, `SetTenantPlan` 405 | 23, 24, 25, 42, 43, 61, 65, 74, 83, 87, 97, 119, 134, 172, 198, 227, 234, 235, 236, 237, 238, 239, 240, 241, 242, 243, 244, 245, 246, 254, 256, 260, 286, 330, 338, 374, 377, 383, 398, 400, 402, 418, 424, 436, 439 |
| `backend/internal/infrastructure/repository/gorm_automation.go` | `CreateRule` 16, `GetRulesByAccountID` 50, `GetRuleByID` 63, `GetRulesByPageAndTrigger` 72, `GetRulesByPageAndType` 85, `UpdateRule` 98, `CreateFlow` 119, `GetFlowsByAccountID` 159, `GetFlowByID` 201, `UpdateFlow` 222, `UpdateFlowStatus` 268, `DeleteFlow` 279, `DeleteRule` 290, `toDomainAutomationRule` 294 | 41, 52, 65, 74, 87, 99, 123, 139, 145, 203, 205, 223, 224, 229, 248, 254, 269, 274, 280, 285, 291 |
| `backend/internal/infrastructure/repository/gorm_billing.go` | `ListPlans` 13, `GetSubscription` 32, `UpsertSubscription` 62, `CreateTransaction` 95, `UpdateTransactionStatus` 117, `ListTransactions` 124 | 15, 34, 65, 67, 89, 111, 118, 126 |
| `backend/internal/infrastructure/repository/gorm_chat.go` | `NewGormChat` 16, `SaveMessage` 20, `GetRecentMessages` 38 | 35 |
| `backend/internal/infrastructure/repository/gorm_product.go` | `ListProducts` 13, `SaveProduct` 49, `GetProduct` 101, `DeleteProduct` 136 | 15, 84, 89, 103, 137 |
| `backend/internal/infrastructure/repository/gorm_reply.go` | `CreateSet` 15, `GetSetsByAccountID` 36, `GetSetByID` 51, `UpdateSet` 63, `DeleteSet` 70, `UpdateItems` 75, `toDomainReplySet` 111 | 27, 38, 40, 53, 55, 64, 72, 82, 102 |
| `backend/internal/infrastructure/repository/gorm_repository.go` | `NewGorm` 18, `FindByEmail` 20, `FindByID` 28, `ListForUser` 36, `FindMembership` 48, `mapUser` 58, `mapMembership` 61, `mapError` 83, `FindByFacebookID` 90, `RegisterFacebookUser` 98 | 22, 30, 38, 50, 92, 110, 113, 120, 136, 144, 153, 157 |
| `backend/internal/infrastructure/repository/gorm_team.go` | `CreateUser` 14, `ListMembers` 27, `AddMember` 62, `UpdateMemberRole` 87, `RemoveMember` 119, `EnsureDefaultAccount` 123 | 21, 29, 41, 69, 70, 79, 88, 90, 95, 100, 111, 120, 130, 132, 144, 154, 159 |
| `backend/internal/infrastructure/repository/memory_automation.go` | `CreateRule` 16, `GetRulesByAccountID` 28, `GetRuleByID` 41, `GetRulesByPageAndTrigger` 51, `GetRulesByPageAndType` 63, `UpdateRule` 75, `DeleteRule` 86, `CreateFlow` 96, `GetFlowsByAccountID` 112, `GetFlowByID` 149, `UpdateFlow` 180, `UpdateFlowStatus` 207, `DeleteFlow` 229 | — |
| `backend/internal/infrastructure/repository/memory_product.go` | `ListProducts` 12, `SaveProduct` 48, `GetProduct` 91, `DeleteProduct` 125 | — |
| `backend/internal/infrastructure/repository/memory_reply.go` | `CreateSet` 16, `GetSetsByAccountID` 29, `GetSetByID` 42, `UpdateSet` 53, `DeleteSet` 65, `UpdateItems` 75, `cloneReplySet` 94 | — |
| `backend/internal/infrastructure/repository/memory_repository.go` | `NewMemory` 24, `FindByEmail` 32, `FindByID` 44, `ListForUser` 55, `FindMembership` 64, `CreateUser` 78, `ListMembers` 79, `AddMember` 82, `UpdateMemberRole` 85, `RemoveMember` 88, `EnsureDefaultAccount` 91, `ListPlans` 95, `GetSubscription` 96, `UpsertSubscription` 99, `CreateTransaction` 102, `UpdateTransactionStatus` 105, `ListTransactions` 108 | — |
| `backend/internal/infrastructure/meta/graph_connector.go` | `SetChatStream` 95, `SetAutomationProvider` 99, `SetLeadSink` 102, `NewGraphConnector` 104, `refreshConnectedPageSubscriptions` 133, `cleanupRoutine` 157, `fetchNameViaConversation` 205, `GetProfile` 268, `encryptToken` 325, `decryptToken` 351, `loadState` 381, `persistStateLocked` 417, `writePersistentState` 425, `VerifyWebhook` 452, `claimWebhookEvent` 456, `ReceiveWebhook` 466, `sendPageCommandReplySet` 1425, `resolveAdHierarchy` 1470, `getAdID` 1563, `ruleModelToDomain` 1598, `bindingKey` 1623, `releaseReply` 1627, `resolveReplyItems` 1633, `resolveReplyItemsContext` 1637, `formatProductNumber` 1688, `formatProductInteger` 1695, `productReply` 1702, `replySteps` 1710, `matchesKeywords` 1727, `isAskingPrice` 1766, `findPage` 1781, `AuthorizationURL` 1888, `CompleteAuthorization` 1926, `AttachAccount` 1969, `ListPages` 2068, `WhatsAppDiagnostics` 2291, `PagePicture` 2317, `debugToken` 2407, `isPageSubscribed` 2416, `SubscribePageOnMeta` 2447, `ConnectPage` 2489, `DisconnectPage` 2571, `CountConnectedPages` 2667, `ListPosts` 2712, `userToken` 2744, `splitPermissions` 2820, `exchangeLongLivedUserToken` 2824, `storeUserToken` 2850, `ListAdAccounts` 2880, `ListCampaigns` 2957, `ListAds` 3007, `numberPointer` 3083, `selectedInsightResult` 3094, `selectedConversionValue` 3128, `firstROAS` 3138, `extractMessagingMetric` 3149, `extractPurchaseMetric` 3177, `extractVideoMetrics` 3203, `insightItem` 3239, `fetchInsightRows` 3307, `fetchHourlyInsightRows` 3344, `fetchAdEntities` 3416, `fetchPlacementInsightRows` 3466, `applyCreativeDetails` 3496, `AdsInsights` 3517, `targetingNames` 3924, `audienceNumber` 3941, `AudienceAnalysis` 3956, `UpdateAdEntityStatus` 4027, `UpdateAdEntityBudget` 4063, `ListProductBindings` 4099, `SaveProductBinding` 4115, `SaveProductBindings` 4146, `ListReplyFlows` 4180, `SaveReplyFlow` 4190, `SendMessage` 4211, `SendSenderAction` 4260, `SendMedia` 4288, `sendPrivateReply` 4375, `replyToComment` 4401, `likeComment` 4427, `truncateRunes` 4440, `resolveMediaURL` 4448, `fetchPostImage` 4466, `sendPrivateGenericTemplate` 4492, `fetchPages` 4561, `diagnosticIssue` 4711, `applyWhatsAppPermissions` 4719, `getJSON` 4744, `graphResponseError` 4769, `SetProductRepo` 4783, `fetchBreakdownInsightRows` 4787, `Demographics` 4819 | 137, 193, 462, 581, 602, 701, 1016, 1051, 1073, 1088, 1213, 1335, 1655, 1801, 1817, 1842, 1858, 1861, 1991, 2007, 2010, 2041, 2090, 2126, 2177, 2183, 2186, 2197, 2213, 2252, 2253, 2263, 2552, 2554, 2648, 2650, 2681, 2683, 2688, 2690, 2758, 2874, 4225, 4302 |
| `backend/internal/infrastructure/meta/whatsapp.go` | `sendWhatsAppMessage` 19, `sendWhatsAppMedia` 36, `executeWhatsAppRequest` 62, `processWhatsAppWebhook` 124, `sendWhatsAppReplySet` 248 | — |
| `backend/internal/infrastructure/meta/whatsapp_signup.go` | `WhatsAppSignupConfig` 18, `CompleteWhatsAppSignup` 30, `ConnectWhatsAppDirect` 149, `subscribeWhatsAppBusinessAccount` 256, `whatsAppPhoneNumbers` 290, `whatsAppProfilePicture` 301, `firstNonEmpty` 314, `cachePage` 323, `persistedWhatsAppPages` 335 | 125, 233, 341 |
