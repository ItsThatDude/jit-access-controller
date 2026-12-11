package v1alpha1

import (
	"context"
	"net/http"
	"reflect"

	admissionv1 "k8s.io/api/admission/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	accessv1alpha1 "github.com/itsthatdude/jit-access-controller/api/v1alpha1"
	"github.com/itsthatdude/jit-access-controller/internal/policy"
	"github.com/itsthatdude/jit-access-controller/internal/utils"
)

// +kubebuilder:webhook:path=/validate-access-antware-xyz-v1alpha1-clusteraccessrequest,mutating=false,failurePolicy=fail,sideEffects=None,groups=access.antware.xyz,resources=clusteraccessrequests,verbs=create;update,versions=v1alpha1,name=vclusteraccessrequest-v1alpha1.kb.io,admissionReviewVersions=v1

type ClusterAccessRequestValidator struct {
	decoder                admission.Decoder
	client                 client.Client
	namespace              string
	serviceAccount         string
	frontendServiceAccount string
	PolicyManager          *policy.PolicyManager
	PolicyResolver         *policy.PolicyResolver
}

func SetupClusterAccessRequestWebhookWithManager(mgr ctrl.Manager, namespace, serviceAccount string, frontendServiceAccount string, policyManager *policy.PolicyManager) {
	mgr.GetWebhookServer().Register(
		"/validate-access-antware-xyz-v1alpha1-clusteraccessrequest",
		&admission.Webhook{Handler: &ClusterAccessRequestValidator{
			decoder:                admission.NewDecoder(mgr.GetScheme()),
			client:                 mgr.GetClient(),
			namespace:              namespace,
			serviceAccount:         serviceAccount,
			frontendServiceAccount: frontendServiceAccount,
			PolicyManager:          policyManager,
			PolicyResolver:         &policy.PolicyResolver{},
		}},
	)
}

func (v *ClusterAccessRequestValidator) Handle(ctx context.Context, req admission.Request) admission.Response {
	obj := &accessv1alpha1.ClusterAccessRequest{}
	isController := utils.IsController(v.namespace, v.serviceAccount, req.UserInfo)
	isFrontend := utils.IsController(v.namespace, v.frontendServiceAccount, req.UserInfo)

	if err := v.decoder.Decode(req, obj); err != nil {
		return admission.Errored(http.StatusBadRequest, err)
	}

	if req.Operation == admissionv1.Delete {
		return admission.Allowed("deletion is allowed")
	}

	if req.Operation == admissionv1.Update && isController {
		return admission.Allowed("jit-access-controller-manager is allowed to update access requests")
	}

	if req.Operation == admissionv1.Create {
		if obj.Spec.Subject == "" {
			return admission.Denied("The subject must be set.")
		}
		if !isFrontend {
			if obj.Spec.Subject != req.UserInfo.Username {
				return admission.Denied("The subject must be the same as the user creating the request.")
			}
			if !reflect.DeepEqual(obj.Spec.Groups, req.UserInfo.Groups) {
				return admission.Denied("The subject's groups must be the same as the user creating the request.")
			}
		}
	}

	if obj.Spec.Role.Name == "" && len(obj.Spec.Permissions) == 0 {
		return admission.Denied("either ClusterRole or Permissions needs to be set")
	}

	policies := v.PolicyManager.GetSnapshot()
	matched_policy := v.PolicyResolver.Resolve(obj, policies)

	if matched_policy == nil {
		return admission.Denied("cluster access request did not match a policy")
	}

	return admission.Allowed("valid")
}
