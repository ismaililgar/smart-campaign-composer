import type { RouteRecordRaw } from 'vue-router'
import CampaignView from './views/CampaignView.vue'
import StartView from './views/StartView.vue'

export const routes: RouteRecordRaw[] = [
  { path: '/', component: StartView },
  { path: '/campaigns/:id', component: CampaignView },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]
