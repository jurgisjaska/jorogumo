import { createRouter, createWebHistory } from 'vue-router'
import ControlView from '../views/ControlView.vue'
import CharacterView from '../views/CharacterView.vue'
import FamilyView from '../views/FamilyView.vue'
import CommandsView from '../views/CommandsView.vue'
import ToolsView from '../views/ToolsView.vue'
import DevicesView from '../views/DevicesView.vue'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/',
      name: 'control',
      component: ControlView,
      meta: { title: 'Control & Speech' },
    },
    {
      path: '/character',
      name: 'character',
      component: CharacterView,
      meta: { title: 'Character Library' },
    },
    {
      path: '/family',
      name: 'family',
      component: FamilyView,
      meta: { title: 'Family & Voices' },
    },
    {
      path: '/commands',
      name: 'commands',
      component: CommandsView,
      meta: { title: 'Voice Commands' },
    },
    {
      path: '/tools',
      name: 'tools',
      component: ToolsView,
      meta: { title: 'Tools' },
    },
    {
      path: '/devices',
      name: 'devices',
      component: DevicesView,
      meta: { title: 'Devices' },
    },
    {
      path: '/:pathMatch(.*)*',
      redirect: '/',
    },
  ],
})

router.afterEach((to) => {
  const section = typeof to.meta.title === 'string' ? to.meta.title : 'Control Deck'
  document.title = `${section} — Jorogumo`
})
