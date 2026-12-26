<template lang="pug">
  .dashboard-page
    please-refresh.margin(v-if="fetchError")
    template(v-if="info")
      .title Metrics
      table
        tr(v-for="field in fields")
          td {{ field.label }}
          td {{ info[field.name] }}
  </template>

<script>
  import Service from '../../service'

  import LoadingMixin from '../../mixins/loading'

  import PleaseRefresh from '../../components/PleaseRefresh'

  export default {
    name: 'dashboard-page',
    mixins: [LoadingMixin],
    components: {
      PleaseRefresh
    },
    data() {
      return {
        fetchError: false,
        info: null,
        fields: [
          {label: 'Users', name: 'users_count'},
          {label: 'By Referral', name: 'users_with_referral_count'},
          {label: 'Referral links', name: 'referral_links_count'},
          {label: 'Chats', name: 'chats_count'},
          {label: 'Chats Events', name: 'chats_events_count'},
          {label: 'Chats Updates', name: 'chats_updates_count'},
          {label: 'Chats Started', name: 'chats_started_count'},
          {label: 'Chats Money', name: 'chats_money_count'},
          {label: 'Chats Completed', name: 'chats_completed_count'}
        ]
      }
    },
    created() {
      this.fetchDashboard()
    },
    methods: {
      fetchDashboard() {
        this.$loading(Service.getDashboard())
          .then(({data}) => (this.info = data))
          .catch(err => {
            this.fetchError = true
            this.$toastHTTPError(err)
          })
      }
    }
  }
</script>

<style lang="scss">
  @import '../../style/vars.scss';

  .dashboard-page {
    padding: 20px 30px 50px 0;
    width: 100%;

    .title {
      font-size: 22px;
      margin-bottom: 20px;
    }

    table {
      border-collapse: collapse;
      font-size: 18px;
      td {
        padding-top: 10px;
        padding-bottom: 2px;
        border-bottom: 1px solid $dark-color;
        &:first-child {
          padding-right: 20px;
        }
      }
    }
  }
</style>
