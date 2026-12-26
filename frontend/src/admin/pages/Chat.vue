<template lang="pug">
  .chat-page
    please-refresh.margin(v-if="fetchError")
    .title Chat
    template(v-if="chat")
      table
        tr
          th ID
          th Created
          th Type
          th Title
          th Description
          th Completed
        tr
          td {{ chat.id }}
          td {{ fmtUnix(chat.created_at) }}
          td {{ chat.type }}
          td {{ chat.title || '---' }}
          td {{ chat.description || '---' }}
          td {{ chatCompleted }}
    .updates
      .update(v-for="u in updates" :key=`'update-'+u.id`)
        .header
          router-link(:to="userLink(u.user_id)") {{u.user_name || 'bot'}}
          span [{{ fmtUnix(u.date) }}]
        .content(:class="{ bot: !u.user_name }")
          template(v-if="u.update")
            .quote(v-if="u.update.message && u.update.message.reply_to_message && u.message_text != 'Продолжить'")
              div(v-if="u.update.message.reply_to_message.text" v-for="line in textLines(u.update.message.reply_to_message.text)") {{ line }}
              div(v-else) {{u.update.message.reply_to_message}}
            .pinned(v-if="u.update.message && u.update.message.pinned_message")
              div(v-for="line in textLines(u.update.message.pinned_message.text)") {{ line }}
          div(v-if="u.message_text" v-for="line in textLines(u.message_text)") {{ line }}
          div(v-if="u.caption" v-for="line in textLines(u.caption)") {{ line }}
          a(v-if="u.photo_url" :href="u.photo_url")
            img(:src="u.photo_url")
          .other(v-if="!u.update.message && !u.caption && !u.photo_url"
                 :class="{ expand: u.expand }"
                 @click="expandUpdate(u)")
            span {{u}}
  </template>

<script>
  import Time from '../../time'
  import Service from '../../service'

  import LoadingMixin from '../../mixins/loading'

  import PleaseRefresh from '../../components/PleaseRefresh'

  export default {
    name: 'chat-page',
    mixins: [LoadingMixin],
    components: {
      PleaseRefresh
    },
    data() {
      return {
        fetchError: false,
        chat: null,
        chatCompleted: false,
        updates: []
      }
    },
    created() {
      this.fetchOverview()
    },
    methods: {
      fmtUnix: Time.fmtUnixTimedate,
      fetchOverview() {
        this.$loading(Service.getChatOverview(this.$route.params.chatID))
          .then(({data}) => {
            this.chat = data.chat
            this.updates = data.updates
            this.chatCompleted = data.completed
          })
          .catch(err => {
            this.fetchError = true
            this.$toastHTTPError(err)
          })
      },
      userLink(userID) {
        if (!userID) return '#'
        return `/users/${userID}`
      },
      textLines(text) {
        return text ? text.split('\n') : ''
      },
      expandUpdate(u) {
        this.$set(u, 'expand', !!!u.expand)
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .chat-page {
    padding: 20px 30px 0 0;
    width: 100%;
    display: flex;
    flex-direction: column;
    align-items: flex-start;

    > .title {
      font-size: 30px;
      margin-bottom: 5px;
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

    .updates {
      margin-top: 10px;
      padding: 5px 10px 50px 10px;
      background-color: $fore-color;
      width: 100%;
      height: calc(100vh - 160px);
      overflow: auto;
      display: flex;
      flex-direction: column;
      align-items: flex-start;

      > .update {
        margin-bottom: 10px;

        > .header {
          margin-bottom: 5px;
          a {
            margin-right: 5px;
            color: $action-color;
            font-weight: 500;
            font-size: 16px;
          }
          span {
            font-size: 15px;
          }
        }
        > .content {
          img {
            max-width: 320px;
            max-height: 240px;
          }
          .other {
            overflow: hidden;
            height: 20px;
            cursor: pointer;
            background-color: $border-color;
            &.expand {
              height: initial;
              background-color: inherit;
            }
          }
          &.bot {
            border-left: 6px solid $success-color;
            padding-left: 6px;
          }
          .quote {
            border-left: 6px solid $action-color;
            padding-left: 6px;
          }
          .pinned {
            border-left: 6px solid $accent-color;
            padding-left: 6px;
          }
        }
      }
    }
  }
</style>
