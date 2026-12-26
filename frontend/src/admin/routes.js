import NotFound from './pages/NotFound'
import Dashboard from './pages/Dashboard'
import Users from './pages/Users'
import User from './pages/User'
import Chats from './pages/Chats'
import Chat from './pages/Chat'

export default {
  base: '/admin/',
  mode: 'history',
  routes: [
    {path: '/', redirect: '/dashboard'},
    {path: '/dashboard', component: Dashboard},
    {path: '/users', component: Users},
    {path: '/users/:userID', component: User},
    {path: '/chats', component: Chats},
    {path: '/chats/:chatID', component: Chat},
    {path: '*', component: NotFound}
  ],
  scrollBehavior(to, from, savedPosition) {
    if (to.hash) {
      const scroll = window.scrollTo({
        top: document.querySelector(to.hash).offsetTop,
        behavior: 'smooth'
      })
      setTimeout(scroll, 500)
    }
    return savedPosition || {x: 0, y: 0}
  }
}
