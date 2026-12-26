<template lang="pug">
  .users-page
    please-refresh.margin(v-if="fetchError")
    template(v-else)
      .users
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
            th Chats
            th Referrals
            th
          tr(v-for="user in users" :key="'row-'+user.id")
            td
              router-link(:to="userLink(user.id)") {{ user.id }}
            td {{ fmtUnix(user.created_at) }}
            td {{ user.first_name || '---' }}
            td {{ user.last_name || '---' }}
            td {{ user.username || '---' }}
            td {{ user.lang_code.toUpperCase() || '---' }}
            td {{ user.is_premium }}
            td
              span(v-if="!user.invited_by_user_id") ---
              router-link(v-else :to="userLink(user.invited_by_user_id)") {{ showUser(user.invited_by_user_id) }}
            td {{ user.chats_count }}
            td {{ user.referrals_count }}
            td
              .action(v-if="user.invited_by_user_id" @click.prevent="onClearReferral(user)") Revoke invite
</template>

<script>
  import Time from '../../time'
  import Service from '../../service'

  import LoadingMixin from '../../mixins/loading'
  import PleaseRefresh from '../../components/PleaseRefresh'

  export default {
    name: 'users-page',
    mixins: [LoadingMixin],
    components: {
      PleaseRefresh
    },
    data() {
      return {
        fetchError: false,
        users: []
      }
    },
    created() {
      this.fetchUsers()
    },
    methods: {
      fmtUnix: Time.fmtUnixTimedate,
      fetchUsers() {
        this.$loading(Service.getUsers())
          .then(({data}) => (this.users = data))
          .catch(err => {
            this.fetchError = true
            this.$toastHTTPError(err)
          })
      },
      onClearReferral(user) {
        if (confirm('delete referral?')) {
          this.$loading(Service.userClearReferral(user.id))
            .then(() => {
              user.invited_by_user_id = null
            })
            .catch(err => this.$toastHTTPError(err))
        }
      },
      userLink(userID) {
        return `/users/${userID}`
      },
      showUser(userID) {
        const u = this.users.find(u => u.id == userID)
        return this.fmtUser(u)
      },
      fmtUser(u) {
        if (!u) return ''
        if (u.username) return u.username
        if (u.last_name) return u.first_name + ' ' + u.last_name
        return u.first_name
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .users-page {
    padding: 20px 30px 50px 0;
    width: 100%;

    .users {
      display: flex;
      flex-wrap: wrap;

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
  }
</style>
