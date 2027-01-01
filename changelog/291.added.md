A runner can have several versions of Ansible, and each playbook run, saved job or command on devices
can choose one as its **Ansible environment**. Install them on the page of a device list, for example
ansible-core 2.16 for hosts with an old Python such as RHEL 8. ansible-core 2.16 is now the oldest
version that Agartha is tested with, and **Check runner** warns about older ones.
