<template lang="pug">
  .user-page
    please-refresh.margin(v-if="fetchError")
    template(v-if="user")
      .username [{{user.username}}] {{user.first_name}} {{user.last_name}}
      table
        tr
          th ID
          th Created
          th Firstname
          th Lastname
          th Username
          th Language
          th IsPremium
          th InvitedBy
          th Referrals
        tr
          td {{ user.id }}
          td {{ fmtUnix(user.created_at) }}
          td {{ user.first_name || '---' }}
          td {{ user.last_name || '---' }}
          td {{ user.username || '---' }}
          td {{ user.lang_code.toUpperCase() || '---' }}
          td {{ user.is_premium }}
          td
            span(v-if="!user.invited_by_user_id") ---
            router-link(v-else :to="userLink(user.invited_by_user_id)") {{ invitedByUserName }}
          td {{ referralsCount }}
    .group Chats
    span(v-if="!chats.length")
    table(v-else)
      tr
        th ID
        th Created
        th Type
        th Title
        th Description
        th Events
        th Updates
      tr(v-for="chat in chats" :key="'row-'+chat.id")
        td
          router-link(:to="chatLink(chat)") {{chat.id}}
        td {{ fmtUnix(chat.created_at) }}
        td {{ chat.type }}
        td {{ chat.title || '---' }}
        td {{ chat.description || '---' }}
        td {{ chat.events_count }}
        td {{ chat.updates_count }}
  </template>

<script>
  import Time from '../../time'
  import Service from '../../service'

  import LoadingMixin from '../../mixins/loading'

  import PleaseRefresh from '../../components/PleaseRefresh'

  export default {
    name: 'user-page',
    mixins: [LoadingMixin],
    components: {
      PleaseRefresh
    },
    data() {
      return {
        fetchError: false,
        user: null,
        chats: [],
        referralsCount: 0,
        invitedByUserName: ''
      }
    },
    created() {
      this.fetchOverview()
    },
    methods: {
      fmtUnix: Time.fmtUnixTimedate,
      fetchOverview() {
        this.$loading(Service.getUserOverview(this.$route.params.userID))
          .then(({data}) => {
            this.user = data.user
            this.chats = data.chats
            this.referralsCount = data.referrals_count
            this.invitedByUserName = data.invited_by_user_name
          })
          .catch(err => {
            this.fetchError = true
            this.$toastHTTPError(err)
          })
      },
      chatLink(chat) {
        return `/chats/${chat.id}`
      },
      userLink(userID) {
        return `/users/${userID}`
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .user-page {
    padding: 20px 30px 50px 0;
    width: 100%;

    .username {
      font-size: 30px;
      margin-bottom: 10px;
    }

    .group {
      font-size: 20px;
      margin-top: 20px;
    }

    table {
      max-width: 100%;
      border-collapse: collapse;
      a {
        display: table-row;
        color: $action-color;
      }
      th {
        text-align: left;
        padding: 10px 20px 10px 20px;
      }
      td {
        padding: 10px 40px 10px 20px;
        vertical-align: middle;
      }
      i {
        color: $accent-color;
      }
      tr:not(:first-child) {
        color: $main-color;
        border: 1px solid $border-color;
        background-color: $fore-color;
      }
      .action {
        color: $accent-color;
        cursor: pointer;
        white-space: nowrap;
      }
    }
  }
</style>
