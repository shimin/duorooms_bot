import http from 'axios'

http.defaults.xsrfCookieName = '_csrf'
http.defaults.xsrfHeaderName = 'X-CSRF-Token'

http.interceptors.response.use(
  response => response,
  error => {
    if (error.response.status === 401 /* status unauthorized */) {
      window.location.href = '/'
    }
    return Promise.reject(error)
  }
)

const dashboardService = {
  getDashboard() {
    return http.get('/api/v1/dashboard')
  }
}

const usersService = {
  getUsers() {
    return http.get('/api/v1/users')
  },
  userClearReferral(userID) {
    return http.delete(`/api/v1/users/${userID}/referral`)
  },
  getUserOverview(userID) {
    return http.get(`/api/v1/users/${userID}/overview`)
  }
}

const chatsService = {
  getChats() {
    return http.get('/api/v1/chats')
  },
  getChatOverview(chatID) {
    return http.get(`/api/v1/chats/${chatID}/overview`)
  }
}

const uploader = {
  uploadFile(field, file, url, progressCallback) {
    const fd = new FormData()
    fd.append(field, file)
    const params = {
      method: 'POST',
      url: url,
      data: fd,
      onUploadProgress: e => {
        const percent = (e.loaded * 100) / e.total
        progressCallback(percent)
      }
    }
    return http(params)
  }
}

const video = {
  getVideoUpdates(myid) {
    return http.get(`/api/v1/video/updates/${myid}`)
  },
  pushVideoUpdate(myid, update) {
    return http.post(`/api/v1/video/updates/${myid}`, update)
  },
  clearVideoUpdates() {
    return http.delete(`/api/v1/video/updates`)
  }
}

const service = {
  ...uploader,
  //
  ...dashboardService,
  ...usersService,
  ...chatsService,
  //
  ...video
}

export default service
