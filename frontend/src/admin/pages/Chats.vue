<template lang="pug">
  .chats-page
    please-refresh.margin(v-if="fetchError")
    template(v-else)
      .chats
        table
          tr
            th ID
            th Created
            th Type
            th Title
            th Owner
            th Events
            th Updates
            th Completed
          tr(v-for="chat in chats" :key="'row-'+chat.id")
            td
              router-link(:to="chatLink(chat)") {{chat.id}}
            td {{ fmtUnix(chat.created_at) }}
            td {{ chat.type }}
            td {{ chat.title || '---' }}
            td
              router-link(:to="userLink(chat.owner_user_id)") {{ chat.owner_name }}
            td {{ chat.events_count }}
            td {{ chat.updates_count }}
            td {{ chat.completed }}
</template>

<script>
  import Time from '../../time'
  import Service from '../../service'

  import LoadingMixin from '../../mixins/loading'
  import PleaseRefresh from '../../components/PleaseRefresh'

  export default {
    name: 'chats-page',
    mixins: [LoadingMixin],
    components: {
      PleaseRefresh
    },
    data() {
      return {
        fetchError: false,
        chats: []
      }
    },
    created() {
      this.fetchChats()
    },
    methods: {
      fmtUnix: Time.fmtUnixTimedate,
      fetchChats() {
        this.$loading(Service.getChats())
          .then(({data}) => (this.chats = data))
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

  .chats-page {
    padding: 20px 30px 50px 0;
    width: 100%;

    .chats {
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
      }
    }
  }
</style>
